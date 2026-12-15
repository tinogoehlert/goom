package game

import (
	. "github.com/tinogoehlert/goom/internal/fixed"
)

// divlineSide returns 0 (front), 1 (back) or 2 (on the line).
func divlineSide(x, y Fixed, l *divline) int {
	if l.dx == 0 {
		if x == l.x {
			return 2
		}
		if x <= l.x {
			return b2i(l.dy > 0)
		}
		return b2i(l.dy < 0)
	}
	if l.dy == 0 {
		if y == l.y {
			return 2
		}
		if y <= l.y {
			return b2i(l.dx < 0)
		}
		return b2i(l.dx > 0)
	}
	dx, dy := x-l.x, y-l.y
	left := int64(l.dy>>FracBits) * int64(dx>>FracBits)
	right := int64(dy>>FracBits) * int64(l.dx>>FracBits)
	if right < left {
		return 0
	}
	if left == right {
		return 2
	}
	return 1
}

func (w *World) crossSubsector(num int) bool {
	m := &w.mp
	ss := &w.Level.Subsectors[num]
	for i := range ss.NumLines {
		seg := &w.Level.Segs[ss.FirstLine+i]
		line := seg.Line
		if line.ValidCount == w.validCount {
			continue
		}
		line.ValidCount = w.validCount
		v1, v2 := line.V1, line.V2
		if divlineSide(v1.X, v1.Y, &m.strace) == divlineSide(v2.X, v2.Y, &m.strace) {
			continue
		}
		divl := divline{v1.X, v1.Y, v2.X - v1.X, v2.Y - v1.Y}
		if divlineSide(m.strace.x, m.strace.y, &divl) == divlineSide(m.t2x, m.t2y, &divl) {
			continue
		}
		if line.Flags&MLTwoSided == 0 || seg.BackSector == nil {
			return false
		}
		front, back := seg.FrontSector, seg.BackSector
		if front.FloorHeight == back.FloorHeight && front.CeilingHeight == back.CeilingHeight {
			continue
		}
		openTop := min(front.CeilingHeight, back.CeilingHeight)
		openBottom := max(front.FloorHeight, back.FloorHeight)
		if openBottom >= openTop {
			return false
		}
		frac := interceptVector(&m.strace, &divl)
		if frac == 0 {
			continue
		}
		if front.FloorHeight != back.FloorHeight {
			if s := Div(openBottom-m.sightZStart, frac); s > m.bottomSlope {
				m.bottomSlope = s
			}
		}
		if front.CeilingHeight != back.CeilingHeight {
			if s := Div(openTop-m.sightZStart, frac); s < m.topSlope {
				m.topSlope = s
			}
		}
		if m.topSlope <= m.bottomSlope {
			return false
		}
	}
	return true
}

func (w *World) crossBSPNode(bspnum int) bool {
	if bspnum&NFSubsector != 0 {
		if bspnum == 0xffff {
			return w.crossSubsector(0)
		}
		return w.crossSubsector(bspnum &^ NFSubsector)
	}
	n := &w.Level.Nodes[bspnum]
	dl := divline{n.X, n.Y, n.Dx, n.Dy}
	side := divlineSide(w.mp.strace.x, w.mp.strace.y, &dl)
	if side == 2 {
		side = 0
	}
	if !w.crossBSPNode(int(n.Children[side])) {
		return false
	}
	if side == divlineSide(w.mp.t2x, w.mp.t2y, &dl) {
		return true
	}
	return w.crossBSPNode(int(n.Children[side^1]))
}

func (w *World) CheckSight(t1, t2 *Mobj) bool {
	l := w.Level
	s1, s2 := t1.Subsector.Sector.ID, t2.Subsector.Sector.ID
	pnum := s1*len(l.Sectors) + s2
	if len(l.Reject) > pnum>>3 && l.Reject[pnum>>3]&(1<<(pnum&7)) != 0 {
		return false
	}
	w.validCount++
	m := &w.mp
	m.sightZStart = t1.Z + t1.Height - t1.Height>>2
	m.topSlope = t2.Z + t2.Height - m.sightZStart
	m.bottomSlope = t2.Z - m.sightZStart
	m.strace = divline{t1.X, t1.Y, t2.X - t1.X, t2.Y - t1.Y}
	m.t2x, m.t2y = t2.X, t2.Y
	if len(l.Nodes) == 0 {
		return w.crossSubsector(0)
	}
	return w.crossBSPNode(len(l.Nodes) - 1)
}
