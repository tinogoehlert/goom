package doom

import (
	"github.com/tinogoehlert/goom/internal/fixed"
	"github.com/tinogoehlert/goom/internal/game"
)

// Extension adds outside behavior such as k8s_doom. It may only change the
// world in Attach and Tic. Off in net games.
type Extension interface {
	// Attach runs for every new or loaded level.
	Attach(w *game.World)
	// Tic runs before every world tick.
	Tic(w *game.World)
	// Label is shown while aiming at mo; "" for none.
	Label(mo *game.Mobj) string
	Close()
}

func (g *Game) extensionsOn() bool { return len(g.opts.Extensions) > 0 && !g.netGame() }

func (g *Game) attachExtensions() {
	if !g.extensionsOn() {
		return
	}
	for _, e := range g.opts.Extensions {
		e.Attach(g.world)
	}
	g.aimLabel = ""
}

func (g *Game) ticExtensions() {
	if !g.extensionsOn() {
		return
	}
	for _, e := range g.opts.Extensions {
		e.Tic(g.world)
	}
}

func (g *Game) updateAimLabel() {
	g.aimLabel, g.aimMo = "", nil
	if !g.extensionsOn() {
		return
	}
	mo := g.world.AimTarget(g.player)
	if mo == nil {
		return
	}
	for _, e := range g.opts.Extensions {
		if l := e.Label(mo); l != "" {
			g.aimLabel, g.aimMo = l, mo
			return
		}
	}
}

// drawAimLabel must run while the world is interpolated.
func (g *Game) drawAimLabel() {
	mo := g.aimMo
	if g.aimLabel == "" || mo == nil || g.am.active {
		return
	}
	sx, sy, scale, ok := g.r.Project(mo.X, mo.Y, mo.Z+mo.Height)
	if !ok {
		return
	}
	// full HUD size up close, half from about two monster lengths
	full := fixed.Int(g.v.scale)
	f := min(max(fixed.Mul(scale, fixed.One*4/5), full/2), full)
	f = max(f, fixed.One)
	s := g.aimLabel
	maxW := fixed.Int(g.v.width - 8)
	for len(s) > 4 && fixed.Mul(fixed.Int(g.v.textWidth(s)), f) > maxW {
		s = s[:len(s)-4] + "..."
	}
	gap := int(fixed.Mul(fixed.Int(4), f) >> fixed.FracBits)
	height := int(fixed.Mul(fixed.Int(8), f) >> fixed.FracBits)
	// up close the head is above the screen
	g.v.textScaled(sx, max(sy-gap, height+gap), s, f)
}

func (g *Game) closeExtensions() {
	for _, e := range g.opts.Extensions {
		e.Close()
	}
}
