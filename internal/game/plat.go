package game

import . "github.com/tinogoehlert/goom/internal/fixed"

type platType int

const (
	platPerpetualRaise platType = iota
	platDownWaitUpStay
	platRaiseAndChange
	platRaiseToNearestAndChange
	platBlazeDWUS
)

type platStatus int

const (
	platUp platStatus = iota
	platDown
	platWaiting
	platInStasis
)

const (
	platWait  = 3
	platSpeed = One
)

type plat struct {
	thinkerBase
	typ               platType
	sector            *Sector
	speed, low, high  Fixed
	wait, count       int
	status, oldStatus platStatus
	crush             bool
	tag               int
}

func (p *plat) think(w *World) {
	sec := p.sector
	switch p.status {
	case platUp:
		res := w.movePlane(sec, p.speed, p.high, p.crush, false, 1)
		if (p.typ == platRaiseAndChange || p.typ == platRaiseToNearestAndChange) && w.LevelTime&7 == 0 {
			w.startSound(&sec.SoundOrg, "stnmov")
		}
		if res == moveCrushed && !p.crush {
			p.count = p.wait
			p.status = platDown
			w.startSound(&sec.SoundOrg, "pstart")
		} else if res == movePastDest {
			p.count = p.wait
			p.status = platWaiting
			w.startSound(&sec.SoundOrg, "pstop")
			switch p.typ {
			case platBlazeDWUS, platDownWaitUpStay, platRaiseAndChange, platRaiseToNearestAndChange:
				sec.SpecialData = nil
				p.remove()
			}
		}
	case platDown:
		if w.movePlane(sec, p.speed, p.low, false, false, -1) == movePastDest {
			p.count = p.wait
			p.status = platWaiting
			w.startSound(&sec.SoundOrg, "pstop")
		}
	case platWaiting:
		p.count--
		if p.count == 0 {
			if sec.FloorHeight == p.low {
				p.status = platUp
			} else {
				p.status = platDown
			}
			w.startSound(&sec.SoundOrg, "pstart")
		}
	}
}

func (w *World) activePlats(fn func(*plat)) {
	for _, t := range w.thinkers {
		if p, ok := t.(*plat); ok && !p.dead {
			fn(p)
		}
	}
}

func (w *World) doPlat(l *Line, typ platType, amount int) bool {
	rtn := false
	if typ == platPerpetualRaise {
		w.activePlats(func(p *plat) {
			if p.tag == l.Tag && p.status == platInStasis {
				p.status = p.oldStatus
			}
		})
	}
	for _, sec := range w.taggedSectors(l.Tag) {
		if sec.SpecialData != nil {
			continue
		}
		rtn = true
		p := &plat{typ: typ, sector: sec, tag: l.Tag}
		sec.SpecialData = p
		w.addThinker(p)
		switch typ {
		case platRaiseToNearestAndChange:
			p.speed = platSpeed / 2
			if l.FrontSector != nil {
				sec.FloorPic = l.FrontSector.FloorPic
			}
			p.high = nextHighestFloor(sec, sec.FloorHeight)
			p.status = platUp
			sec.Special = 0
			w.startSound(&sec.SoundOrg, "stnmov")
		case platRaiseAndChange:
			p.speed = platSpeed / 2
			if l.FrontSector != nil {
				sec.FloorPic = l.FrontSector.FloorPic
			}
			p.high = sec.FloorHeight + Int(amount)
			p.status = platUp
			w.startSound(&sec.SoundOrg, "stnmov")
		case platDownWaitUpStay, platBlazeDWUS:
			p.speed = platSpeed * 4
			if typ == platBlazeDWUS {
				p.speed = platSpeed * 8
			}
			p.low = min(lowestFloorSurrounding(sec), sec.FloorHeight)
			p.high = sec.FloorHeight
			p.wait = TicRate * platWait
			p.status = platDown
			w.startSound(&sec.SoundOrg, "pstart")
		case platPerpetualRaise:
			p.speed = platSpeed
			p.low = min(lowestFloorSurrounding(sec), sec.FloorHeight)
			p.high = max(highestFloorSurrounding(sec), sec.FloorHeight)
			p.wait = TicRate * platWait
			p.status = platStatus(w.Random() & 1)
			w.startSound(&sec.SoundOrg, "pstart")
		}
	}
	return rtn
}

func (w *World) stopPlat(l *Line) {
	w.activePlats(func(p *plat) {
		if p.status != platInStasis && p.tag == l.Tag {
			p.oldStatus = p.status
			p.status = platInStasis
		}
	})
}
