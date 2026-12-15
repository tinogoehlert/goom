package game

import . "github.com/tinogoehlert/goom/internal/fixed"

// interpState holds the previous tic and, while drawing, the real values.
type interpState struct {
	valid            bool
	prevX, prevY     Fixed
	prevZ            Fixed
	curX, curY, curZ Fixed
}

type sectorInterp struct {
	valid               bool
	prevFloor, prevCeil Fixed
	curFloor, curCeil   Fixed
}

// Larger moves (teleports) snap.
const maxInterpDist = 64 * One

func (w *World) savePrev() {
	w.Mobjs(func(mo *Mobj) {
		mo.interp.valid = true
		mo.interp.prevX, mo.interp.prevY, mo.interp.prevZ = mo.X, mo.Y, mo.Z
	})
	for i := range w.Level.Sectors {
		s := &w.Level.Sectors[i]
		s.interp.valid = true
		s.interp.prevFloor, s.interp.prevCeil = s.FloorHeight, s.CeilingHeight
	}
	w.Player.prevViewZ = w.Player.ViewZ
	w.Player.prevViewValid = true
	for i := range w.Player.PSprites {
		ps := &w.Player.PSprites[i]
		ps.prevSX, ps.prevSY, ps.prevValid = ps.SX, ps.SY, true
	}
}

func lerp(a, b, frac Fixed) Fixed { return a + Mul(b-a, frac) }

// Interpolate blends the previous and current tic for drawing. Call the
// returned function before the next tic.
func (w *World) Interpolate(frac Fixed) (restore func()) {
	if frac >= One {
		return func() {}
	}
	frac = max(frac, 0)
	var mobjs []*Mobj
	w.Mobjs(func(mo *Mobj) {
		in := &mo.interp
		if !in.valid || Abs(mo.X-in.prevX) > maxInterpDist || Abs(mo.Y-in.prevY) > maxInterpDist {
			return
		}
		in.curX, in.curY, in.curZ = mo.X, mo.Y, mo.Z
		mo.X, mo.Y, mo.Z = lerp(in.prevX, mo.X, frac), lerp(in.prevY, mo.Y, frac), lerp(in.prevZ, mo.Z, frac)
		mobjs = append(mobjs, mo)
	})
	secs := w.Level.Sectors
	for i := range secs {
		s := &secs[i]
		in := &s.interp
		in.curFloor, in.curCeil = s.FloorHeight, s.CeilingHeight
		if in.valid {
			s.FloorHeight = lerp(in.prevFloor, s.FloorHeight, frac)
			s.CeilingHeight = lerp(in.prevCeil, s.CeilingHeight, frac)
		}
	}
	p := w.Player
	viewZ := p.ViewZ
	if p.prevViewValid && Abs(p.ViewZ-p.prevViewZ) < maxInterpDist {
		p.ViewZ = lerp(p.prevViewZ, p.ViewZ, frac)
	}
	for i := range p.PSprites {
		ps := &p.PSprites[i]
		ps.curSX, ps.curSY = ps.SX, ps.SY
		// only freshly set up sprites snap
		if ps.prevValid {
			ps.SX, ps.SY = lerp(ps.prevSX, ps.SX, frac), lerp(ps.prevSY, ps.SY, frac)
		}
	}
	return func() {
		for i := range p.PSprites {
			p.PSprites[i].SX, p.PSprites[i].SY = p.PSprites[i].curSX, p.PSprites[i].curSY
		}
		for _, mo := range mobjs {
			mo.X, mo.Y, mo.Z = mo.interp.curX, mo.interp.curY, mo.interp.curZ
		}
		for i := range secs {
			secs[i].FloorHeight, secs[i].CeilingHeight = secs[i].interp.curFloor, secs[i].interp.curCeil
		}
		p.ViewZ = viewZ
	}
}

// CanTurn reports whether turning input currently has an effect.
func (p *Player) CanTurn() bool {
	return p.Mo != nil && p.State == PlayerLive && p.Mo.ReactionTime == 0 && p.Mo.Flags&MFJustAttacked == 0
}
