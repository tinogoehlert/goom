package game

import . "github.com/tinogoehlert/goom/internal/fixed"

type moveResult int

const (
	moveOk moveResult = iota
	moveCrushed
	movePastDest
)

func (w *World) movePlane(sec *Sector, speed, dest Fixed, crush bool, ceiling bool, dir int) moveResult {
	h := &sec.FloorHeight
	if ceiling {
		h = &sec.CeilingHeight
	}
	last := *h
	switch {
	case dir < 0 && *h-speed < dest, dir > 0 && *h+speed > dest:
		*h = dest
		if w.changeSector(sec, crush) {
			*h = last
			w.changeSector(sec, crush)
		}
		return movePastDest
	}
	*h += Fixed(dir) * speed
	if w.changeSector(sec, crush) {
		// floors moving down and ceilings moving up never get stuck
		if (!ceiling && dir < 0) || (ceiling && dir > 0) {
			*h = last
			w.changeSector(sec, crush)
			return moveCrushed
		}
		if crush {
			return moveCrushed
		}
		*h = last
		w.changeSector(sec, crush)
		return moveCrushed
	}
	return moveOk
}
