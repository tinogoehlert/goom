package game

import . "github.com/tinogoehlert/goom/internal/fixed"

func nextSector(l *Line, sec *Sector) *Sector {
	if l.Flags&MLTwoSided == 0 {
		return nil
	}
	if l.FrontSector == sec {
		return l.BackSector
	}
	return l.FrontSector
}

func lowestFloorSurrounding(sec *Sector) Fixed {
	f := sec.FloorHeight
	for _, l := range sec.Lines {
		if o := nextSector(l, sec); o != nil && o.FloorHeight < f {
			f = o.FloorHeight
		}
	}
	return f
}

func highestFloorSurrounding(sec *Sector) Fixed {
	f := Fixed(-500 * One)
	for _, l := range sec.Lines {
		if o := nextSector(l, sec); o != nil && o.FloorHeight > f {
			f = o.FloorHeight
		}
	}
	return f
}

func nextHighestFloor(sec *Sector, current Fixed) Fixed {
	found := false
	best := Max
	for _, l := range sec.Lines {
		if o := nextSector(l, sec); o != nil && o.FloorHeight > current && o.FloorHeight < best {
			best = o.FloorHeight
			found = true
		}
	}
	if !found {
		return current
	}
	return best
}

func lowestCeilingSurrounding(sec *Sector) Fixed {
	h := Max
	for _, l := range sec.Lines {
		if o := nextSector(l, sec); o != nil && o.CeilingHeight < h {
			h = o.CeilingHeight
		}
	}
	return h
}

func highestCeilingSurrounding(sec *Sector) Fixed {
	h := Fixed(0)
	for _, l := range sec.Lines {
		if o := nextSector(l, sec); o != nil && o.CeilingHeight > h {
			h = o.CeilingHeight
		}
	}
	return h
}

func minSurroundingLight(sec *Sector, maxLight int) int {
	m := maxLight
	for _, l := range sec.Lines {
		if o := nextSector(l, sec); o != nil && o.LightLevel < m {
			m = o.LightLevel
		}
	}
	return m
}

func (w *World) taggedSectors(tag int) []*Sector {
	var out []*Sector
	for i := range w.Level.Sectors {
		if w.Level.Sectors[i].Tag == tag {
			out = append(out, &w.Level.Sectors[i])
		}
	}
	return out
}
