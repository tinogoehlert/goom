package game

import . "github.com/tinogoehlert/goom/internal/fixed"

type ceilingType int

const (
	ceilLowerToFloor ceilingType = iota
	ceilRaiseToHighest
	ceilLowerAndCrush
	ceilCrushAndRaise
	ceilFastCrushAndRaise
	ceilSilentCrushAndRaise
)

const ceilSpeed = One

type ceiling struct {
	thinkerBase
	typ                     ceilingType
	sector                  *Sector
	bottom, top, speed      Fixed
	crush                   bool
	direction, oldDirection int
	tag                     int
}

func (c *ceiling) think(w *World) {
	sec := c.sector
	switch c.direction {
	case 1:
		res := w.movePlane(sec, c.speed, c.top, false, true, 1)
		if w.LevelTime&7 == 0 && c.typ != ceilSilentCrushAndRaise {
			w.startSound(&sec.SoundOrg, "stnmov")
		}
		if res == movePastDest {
			switch c.typ {
			case ceilRaiseToHighest:
				w.removeCeiling(c)
			case ceilSilentCrushAndRaise, ceilFastCrushAndRaise, ceilCrushAndRaise:
				if c.typ == ceilSilentCrushAndRaise {
					w.startSound(&sec.SoundOrg, "pstop")
				}
				c.direction = -1
			}
		}
	case -1:
		res := w.movePlane(sec, c.speed, c.bottom, c.crush, true, -1)
		if w.LevelTime&7 == 0 && c.typ != ceilSilentCrushAndRaise {
			w.startSound(&sec.SoundOrg, "stnmov")
		}
		if res == movePastDest {
			switch c.typ {
			case ceilSilentCrushAndRaise:
				w.startSound(&sec.SoundOrg, "pstop")
				c.speed = ceilSpeed
				c.direction = 1
			case ceilCrushAndRaise:
				c.speed = ceilSpeed
				c.direction = 1
			case ceilFastCrushAndRaise:
				c.direction = 1
			case ceilLowerAndCrush, ceilLowerToFloor:
				w.removeCeiling(c)
			}
		} else if res == moveCrushed {
			switch c.typ {
			case ceilSilentCrushAndRaise, ceilCrushAndRaise, ceilLowerAndCrush:
				c.speed = ceilSpeed / 8
			}
		}
	}
}

func (w *World) removeCeiling(c *ceiling) {
	c.sector.SpecialData = nil
	c.remove()
}

func (w *World) activeCeilings(fn func(*ceiling)) {
	for _, t := range w.thinkers {
		if c, ok := t.(*ceiling); ok && !c.dead {
			fn(c)
		}
	}
}

func (w *World) doCeiling(l *Line, typ ceilingType) bool {
	rtn := false
	switch typ {
	case ceilFastCrushAndRaise, ceilSilentCrushAndRaise, ceilCrushAndRaise:
		w.activeCeilings(func(c *ceiling) {
			if c.tag == l.Tag && c.direction == 0 {
				c.direction = c.oldDirection
				rtn = true
			}
		})
	}
	for _, sec := range w.taggedSectors(l.Tag) {
		if sec.SpecialData != nil {
			continue
		}
		rtn = true
		c := &ceiling{typ: typ, sector: sec, tag: sec.Tag}
		sec.SpecialData = c
		w.addThinker(c)
		switch typ {
		case ceilFastCrushAndRaise:
			c.crush = true
			c.top = sec.CeilingHeight
			c.bottom = sec.FloorHeight + 8*One
			c.direction = -1
			c.speed = ceilSpeed * 2
		case ceilSilentCrushAndRaise, ceilCrushAndRaise:
			c.crush = true
			c.top = sec.CeilingHeight
			fallthrough
		case ceilLowerAndCrush, ceilLowerToFloor:
			c.bottom = sec.FloorHeight
			if typ != ceilLowerToFloor {
				c.bottom += 8 * One
			}
			c.direction = -1
			c.speed = ceilSpeed
		case ceilRaiseToHighest:
			c.top = highestCeilingSurrounding(sec)
			c.direction = 1
			c.speed = ceilSpeed
		}
	}
	return rtn
}

func (w *World) ceilingCrushStop(l *Line) bool {
	rtn := false
	w.activeCeilings(func(c *ceiling) {
		if c.tag == l.Tag && c.direction != 0 {
			c.oldDirection = c.direction
			c.direction = 0
			rtn = true
		}
	})
	return rtn
}
