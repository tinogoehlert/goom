package game

import (
	. "github.com/tinogoehlert/goom/internal/fixed"
)

const (
	mapBlockShift = FracBits + 7
	mapBlockSize  = 128 * One
	mapBToFrac    = mapBlockShift - FracBits
)

// divline is a line used for intersection tests.
type divline struct{ x, y, dx, dy Fixed }

type intercept struct {
	frac  Fixed
	line  *Line
	thing *Mobj
}

// mapState holds the scratch state of movement and traversal code.
type mapState struct {
	// check position
	tmBBox               [4]Fixed
	tmThing              *Mobj
	tmFlags              int
	tmX, tmY             Fixed
	floatOk              bool
	tmFloorZ, tmCeilingZ Fixed
	tmDropoffZ           Fixed
	ceilingLine          *Line
	specHit              []*Line
	// line opening
	openTop, openBottom Fixed
	openRange, lowFloor Fixed
	// path traversal
	intercepts []intercept
	trace      divline
	earlyOut   bool
	// slide
	slideMo       *Mobj
	bestSlideFrac Fixed
	bestSlideLine *Line
	// attacks
	lineTarget            *Mobj
	shootThing            *Mobj
	shootZ                Fixed
	laDamage              int
	attackRange           Fixed
	aimSlope              Fixed
	topSlope, bottomSlope Fixed
	// use
	useThing *Mobj
	// radius attack
	bombSpot, bombSource *Mobj
	bombDamage           int
	// sector change
	crushChange, noFit bool
	// sight
	sightZStart Fixed
	strace      divline
	t2x, t2y    Fixed
}

func pointOnLineSide(x, y Fixed, l *Line) int {
	if l.Dx == 0 {
		if x <= l.V1.X {
			return b2i(l.Dy > 0)
		}
		return b2i(l.Dy < 0)
	}
	if l.Dy == 0 {
		if y <= l.V1.Y {
			return b2i(l.Dx < 0)
		}
		return b2i(l.Dx > 0)
	}
	dx, dy := x-l.V1.X, y-l.V1.Y
	left := Mul(l.Dy>>FracBits, dx)
	right := Mul(dy, l.Dx>>FracBits)
	return b2i(right >= left)
}

// boxOnLineSide returns 0 or 1, or -1 if the box crosses the line.
func boxOnLineSide(box *[4]Fixed, l *Line) int {
	var p, p2 int
	switch l.SlopeType {
	case stHorizontal:
		p = b2i(box[BoxTop] > l.V1.Y)
		p2 = b2i(box[BoxBottom] > l.V1.Y)
		if l.Dx < 0 {
			p ^= 1
			p2 ^= 1
		}
	case stVertical:
		p = b2i(box[BoxRight] < l.V1.X)
		p2 = b2i(box[BoxLeft] < l.V1.X)
		if l.Dy < 0 {
			p ^= 1
			p2 ^= 1
		}
	case stPositive:
		p = pointOnLineSide(box[BoxLeft], box[BoxTop], l)
		p2 = pointOnLineSide(box[BoxRight], box[BoxBottom], l)
	case stNegative:
		p = pointOnLineSide(box[BoxRight], box[BoxTop], l)
		p2 = pointOnLineSide(box[BoxLeft], box[BoxBottom], l)
	}
	if p == p2 {
		return p
	}
	return -1
}

func pointOnDivlineSide(x, y Fixed, l *divline) int {
	if l.dx == 0 {
		if x <= l.x {
			return b2i(l.dy > 0)
		}
		return b2i(l.dy < 0)
	}
	if l.dy == 0 {
		if y <= l.y {
			return b2i(l.dx < 0)
		}
		return b2i(l.dx > 0)
	}
	dx, dy := x-l.x, y-l.y
	if (l.dy ^ l.dx ^ dx ^ dy) < 0 {
		return b2i((l.dy ^ dx) < 0)
	}
	left := Mul(l.dy>>8, dx>>8)
	right := Mul(dy>>8, l.dx>>8)
	return b2i(right >= left)
}

func lineDivline(l *Line) divline { return divline{l.V1.X, l.V1.Y, l.Dx, l.Dy} }

// interceptVector returns the fractional intercept point along v2.
func interceptVector(v2, v1 *divline) Fixed {
	den := Mul(v1.dy>>8, v2.dx) - Mul(v1.dx>>8, v2.dy)
	if den == 0 {
		return 0
	}
	num := Mul((v1.x-v2.x)>>8, v1.dy) + Mul((v2.y-v1.y)>>8, v1.dx)
	return Div(num, den)
}

func (w *World) lineOpening(l *Line) {
	m := &w.mp
	if l.SideNum[1] == -1 || l.BackSector == nil {
		m.openRange = 0
		return
	}
	front, back := l.FrontSector, l.BackSector
	m.openTop = min(front.CeilingHeight, back.CeilingHeight)
	if front.FloorHeight > back.FloorHeight {
		m.openBottom = front.FloorHeight
		m.lowFloor = back.FloorHeight
	} else {
		m.openBottom = back.FloorHeight
		m.lowFloor = front.FloorHeight
	}
	m.openRange = m.openTop - m.openBottom
}

func (w *World) blockIndex(x, y Fixed) (int, bool) {
	l := w.Level
	bx := int((x - l.BmapOrgX) >> mapBlockShift)
	by := int((y - l.BmapOrgY) >> mapBlockShift)
	if bx < 0 || by < 0 || bx >= l.BmapWidth || by >= l.BmapHeight {
		return 0, false
	}
	return by*l.BmapWidth + bx, true
}

func (w *World) unsetThingPosition(mo *Mobj) {
	if mo.Flags&MFNoSector == 0 {
		if mo.SNext != nil {
			mo.SNext.sprev = mo.sprev
		}
		if mo.sprev != nil {
			mo.sprev.SNext = mo.SNext
		} else if mo.Subsector != nil && mo.Subsector.Sector.ThingList == mo {
			mo.Subsector.Sector.ThingList = mo.SNext
		}
		mo.SNext, mo.sprev = nil, nil
	}
	if mo.Flags&MFNoBlockmap == 0 {
		if mo.bnext != nil {
			mo.bnext.bprev = mo.bprev
		}
		if mo.bprev != nil {
			mo.bprev.bnext = mo.bnext
		} else if i, ok := w.blockIndex(mo.X, mo.Y); ok && w.Level.BlockLinks[i] == mo {
			w.Level.BlockLinks[i] = mo.bnext
		}
		mo.bnext, mo.bprev = nil, nil
	}
}

func (w *World) setThingPosition(mo *Mobj) {
	ss := w.Level.PointInSubsector(mo.X, mo.Y)
	mo.Subsector = ss
	if mo.Flags&MFNoSector == 0 {
		sec := ss.Sector
		mo.sprev = nil
		mo.SNext = sec.ThingList
		if sec.ThingList != nil {
			sec.ThingList.sprev = mo
		}
		sec.ThingList = mo
	}
	if mo.Flags&MFNoBlockmap == 0 {
		if i, ok := w.blockIndex(mo.X, mo.Y); ok {
			link := &w.Level.BlockLinks[i]
			mo.bprev = nil
			mo.bnext = *link
			if *link != nil {
				(*link).bprev = mo
			}
			*link = mo
		} else {
			mo.bnext, mo.bprev = nil, nil
		}
	}
}

func (w *World) blockLinesIterator(x, y int, fn func(*Line) bool) bool {
	l := w.Level
	if x < 0 || y < 0 || x >= l.BmapWidth || y >= l.BmapHeight {
		return true
	}
	for _, i := range l.Blockmap[y*l.BmapWidth+x] {
		ld := &l.Lines[i]
		if ld.ValidCount == w.validCount {
			continue
		}
		ld.ValidCount = w.validCount
		if !fn(ld) {
			return false
		}
	}
	return true
}

func (w *World) blockThingsIterator(x, y int, fn func(*Mobj) bool) bool {
	l := w.Level
	if x < 0 || y < 0 || x >= l.BmapWidth || y >= l.BmapHeight {
		return true
	}
	for mo := l.BlockLinks[y*l.BmapWidth+x]; mo != nil; {
		next := mo.bnext
		if !fn(mo) {
			return false
		}
		mo = next
	}
	return true
}

// path traversal flags
const (
	ptAddLines  = 1
	ptAddThings = 2
	ptEarlyOut  = 4
)

func (w *World) addLineIntercepts(ld *Line) bool {
	m := &w.mp
	t := &m.trace
	var s1, s2 int
	if t.dx > One*16 || t.dy > One*16 || t.dx < -One*16 || t.dy < -One*16 {
		s1 = pointOnDivlineSide(ld.V1.X, ld.V1.Y, t)
		s2 = pointOnDivlineSide(ld.V2.X, ld.V2.Y, t)
	} else {
		s1 = pointOnLineSide(t.x, t.y, ld)
		s2 = pointOnLineSide(t.x+t.dx, t.y+t.dy, ld)
	}
	if s1 == s2 {
		return true
	}
	dl := lineDivline(ld)
	frac := interceptVector(t, &dl)
	if frac < 0 {
		return true
	}
	if m.earlyOut && frac < One && ld.BackSector == nil {
		return false
	}
	m.intercepts = append(m.intercepts, intercept{frac: frac, line: ld})
	return true
}

func (w *World) addThingIntercepts(th *Mobj) bool {
	m := &w.mp
	t := &m.trace
	var x1, y1, x2, y2 Fixed
	if (t.dx ^ t.dy) > 0 {
		x1, y1 = th.X-th.Radius, th.Y+th.Radius
		x2, y2 = th.X+th.Radius, th.Y-th.Radius
	} else {
		x1, y1 = th.X-th.Radius, th.Y-th.Radius
		x2, y2 = th.X+th.Radius, th.Y+th.Radius
	}
	if pointOnDivlineSide(x1, y1, t) == pointOnDivlineSide(x2, y2, t) {
		return true
	}
	dl := divline{x1, y1, x2 - x1, y2 - y1}
	frac := interceptVector(t, &dl)
	if frac < 0 {
		return true
	}
	m.intercepts = append(m.intercepts, intercept{frac: frac, thing: th})
	return true
}

func (w *World) traverseIntercepts(fn func(*intercept) bool, maxFrac Fixed) bool {
	ic := w.mp.intercepts
	for range ic {
		dist := Max
		var in *intercept
		for i := range ic {
			if ic[i].frac < dist {
				dist = ic[i].frac
				in = &ic[i]
			}
		}
		if dist > maxFrac || in == nil {
			return true
		}
		if !fn(in) {
			return false
		}
		in.frac = Max
	}
	return true
}

// pathTraverse calls fn for the lines and things crossed, nearest first.
func (w *World) pathTraverse(x1, y1, x2, y2 Fixed, flags int, fn func(*intercept) bool) bool {
	m := &w.mp
	l := w.Level
	m.earlyOut = flags&ptEarlyOut != 0
	w.validCount++
	m.intercepts = m.intercepts[:0]
	if (x1-l.BmapOrgX)&(mapBlockSize-1) == 0 {
		x1 += One
	}
	if (y1-l.BmapOrgY)&(mapBlockSize-1) == 0 {
		y1 += One
	}
	m.trace = divline{x1, y1, x2 - x1, y2 - y1}
	x1 -= l.BmapOrgX
	y1 -= l.BmapOrgY
	xt1, yt1 := int(x1>>mapBlockShift), int(y1>>mapBlockShift)
	x2 -= l.BmapOrgX
	y2 -= l.BmapOrgY
	xt2, yt2 := int(x2>>mapBlockShift), int(y2>>mapBlockShift)

	var mapXStep, mapYStep int
	var partial, xstep, ystep Fixed
	switch {
	case xt2 > xt1:
		mapXStep = 1
		partial = One - ((x1 >> mapBToFrac) & (One - 1))
		ystep = Div(y2-y1, Abs(x2-x1))
	case xt2 < xt1:
		mapXStep = -1
		partial = (x1 >> mapBToFrac) & (One - 1)
		ystep = Div(y2-y1, Abs(x2-x1))
	default:
		partial = One
		ystep = 256 * One
	}
	yintercept := (y1 >> mapBToFrac) + Mul(partial, ystep)
	switch {
	case yt2 > yt1:
		mapYStep = 1
		partial = One - ((y1 >> mapBToFrac) & (One - 1))
		xstep = Div(x2-x1, Abs(y2-y1))
	case yt2 < yt1:
		mapYStep = -1
		partial = (y1 >> mapBToFrac) & (One - 1)
		xstep = Div(x2-x1, Abs(y2-y1))
	default:
		partial = One
		xstep = 256 * One
	}
	xintercept := (x1 >> mapBToFrac) + Mul(partial, xstep)

	mapx, mapy := xt1, yt1
	for range 64 {
		if flags&ptAddLines != 0 && !w.blockLinesIterator(mapx, mapy, w.addLineIntercepts) {
			return false
		}
		if flags&ptAddThings != 0 && !w.blockThingsIterator(mapx, mapy, w.addThingIntercepts) {
			return false
		}
		if mapx == xt2 && mapy == yt2 {
			break
		}
		if int(yintercept>>FracBits) == mapy {
			yintercept += ystep
			mapx += mapXStep
		} else if int(xintercept>>FracBits) == mapx {
			xintercept += xstep
			mapy += mapYStep
		}
	}
	return w.traverseIntercepts(fn, One)
}
