package game

import . "github.com/tinogoehlert/goom/internal/fixed"

type floorType int

const (
	floorLower floorType = iota
	floorLowerToLowest
	floorTurboLower
	floorRaise
	floorRaiseToNearest
	floorRaiseToTexture
	floorLowerAndChange
	floorRaise24
	floorRaise24AndChange
	floorRaiseCrush
	floorRaiseTurbo
	floorDonutRaise
	floorRaise512
)

const floorSpeed = One

type floorMove struct {
	thinkerBase
	typ        floorType
	crush      bool
	sector     *Sector
	direction  int
	newSpecial int
	texture    int
	dest       Fixed
	speed      Fixed
}

func (f *floorMove) think(w *World) {
	res := w.movePlane(f.sector, f.speed, f.dest, f.crush, false, f.direction)
	if w.LevelTime&7 == 0 {
		w.startSound(&f.sector.SoundOrg, "stnmov")
	}
	if res != movePastDest {
		return
	}
	f.sector.SpecialData = nil
	if (f.direction == 1 && f.typ == floorDonutRaise) || (f.direction == -1 && f.typ == floorLowerAndChange) {
		f.sector.Special = f.newSpecial
		f.sector.FloorPic = f.texture
	}
	f.remove()
	w.startSound(&f.sector.SoundOrg, "pstop")
}

func (w *World) doFloorTag(tag int, typ floorType) bool { return w.doFloorLine(&Line{Tag: tag}, typ) }

func (w *World) doFloorLine(l *Line, typ floorType) bool {
	rtn := false
	for _, sec := range w.taggedSectors(l.Tag) {
		if sec.SpecialData != nil {
			continue
		}
		rtn = true
		f := &floorMove{typ: typ, sector: sec, speed: floorSpeed}
		sec.SpecialData = f
		w.addThinker(f)
		switch typ {
		case floorLower:
			f.direction = -1
			f.dest = highestFloorSurrounding(sec)
		case floorLowerToLowest:
			f.direction = -1
			f.dest = lowestFloorSurrounding(sec)
		case floorTurboLower:
			f.direction = -1
			f.speed = floorSpeed * 4
			f.dest = highestFloorSurrounding(sec)
			if f.dest != sec.FloorHeight {
				f.dest += 8 * One
			}
		case floorRaiseCrush, floorRaise:
			f.crush = typ == floorRaiseCrush
			f.direction = 1
			f.dest = min(lowestCeilingSurrounding(sec), sec.CeilingHeight)
			if f.crush {
				f.dest -= 8 * One
			}
		case floorRaiseTurbo:
			f.direction = 1
			f.speed = floorSpeed * 4
			f.dest = nextHighestFloor(sec, sec.FloorHeight)
		case floorRaiseToNearest:
			f.direction = 1
			f.dest = nextHighestFloor(sec, sec.FloorHeight)
		case floorRaise24:
			f.direction = 1
			f.dest = sec.FloorHeight + 24*One
		case floorRaise512:
			f.direction = 1
			f.dest = sec.FloorHeight + 512*One
		case floorRaise24AndChange:
			f.direction = 1
			f.dest = sec.FloorHeight + 24*One
			if l.FrontSector != nil {
				sec.FloorPic = l.FrontSector.FloorPic
				sec.Special = l.FrontSector.Special
			}
		case floorRaiseToTexture:
			f.direction = 1
			minSize := Max
			for _, ln := range sec.Lines {
				if ln.Flags&MLTwoSided == 0 {
					continue
				}
				for _, sn := range ln.SideNum {
					if sn < 0 {
						continue
					}
					if t := w.Level.Sides[sn].BottomTexture; t > 0 {
						minSize = min(minSize, Int(w.Gfx.Textures[t].Height))
					}
				}
			}
			if minSize == Max {
				minSize = 0
			}
			f.dest = sec.FloorHeight + minSize
		case floorLowerAndChange:
			f.direction = -1
			f.dest = lowestFloorSurrounding(sec)
			f.texture = sec.FloorPic
			f.newSpecial = sec.Special
			for _, ln := range sec.Lines {
				if ln.Flags&MLTwoSided == 0 {
					continue
				}
				o := nextSector(ln, sec)
				if o != nil && o.FloorHeight == f.dest {
					f.texture = o.FloorPic
					f.newSpecial = o.Special
					break
				}
			}
		}
	}
	return rtn
}

func (w *World) buildStairs(l *Line, turbo bool) bool {
	speed, size := floorSpeed/4, Fixed(8*One)
	if turbo {
		speed, size = floorSpeed*4, 16*One
	}
	rtn := false
	for _, sec := range w.taggedSectors(l.Tag) {
		if sec.SpecialData != nil {
			continue
		}
		rtn = true
		height := sec.FloorHeight + size
		f := &floorMove{sector: sec, direction: 1, speed: speed, dest: height}
		sec.SpecialData = f
		w.addThinker(f)
		texture := sec.FloorPic
		for {
			ok := false
			for _, ln := range sec.Lines {
				if ln.Flags&MLTwoSided == 0 || ln.FrontSector != sec || ln.BackSector == nil {
					continue
				}
				t := ln.BackSector
				if t.FloorPic != texture {
					continue
				}
				height += size
				if t.SpecialData != nil {
					continue
				}
				sec = t
				f := &floorMove{sector: sec, direction: 1, speed: speed, dest: height}
				sec.SpecialData = f
				w.addThinker(f)
				ok = true
				break
			}
			if !ok {
				break
			}
		}
	}
	return rtn
}

func (w *World) doDonut(l *Line) bool {
	rtn := false
	for _, s1 := range w.taggedSectors(l.Tag) {
		if s1.SpecialData != nil || len(s1.Lines) == 0 {
			continue
		}
		rtn = true
		s2 := nextSector(s1.Lines[0], s1)
		if s2 == nil {
			continue
		}
		for _, ln := range s2.Lines {
			if ln.Flags&MLTwoSided == 0 || ln.BackSector == s1 || ln.BackSector == nil {
				continue
			}
			s3 := ln.BackSector
			f := &floorMove{typ: floorDonutRaise, direction: 1, sector: s2, speed: floorSpeed / 2,
				texture: s3.FloorPic, dest: s3.FloorHeight}
			s2.SpecialData = f
			w.addThinker(f)
			f = &floorMove{typ: floorLower, direction: -1, sector: s1, speed: floorSpeed / 2, dest: s3.FloorHeight}
			s1.SpecialData = f
			w.addThinker(f)
			break
		}
	}
	return rtn
}
