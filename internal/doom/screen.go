package doom

import (
	"github.com/tinogoehlert/goom/internal/game"
	"github.com/tinogoehlert/goom/internal/render"
)

// Supported widths in virtual pixels: 4:3 up to 21:9.
const (
	minWidth = 320
	maxWidth = 560
)

// fitWidth is the virtual width that fills a w:h screen. Doom pixels are
// 1.2 times as tall as wide, so 4:3 needs 320x200.
func fitWidth(w, h int) int {
	vw := w * 240 / h
	return min(max(vw, minWidth), maxWidth) &^ 1
}

// fitScreen matches the frame to the window's aspect ratio.
func (g *Game) fitScreen() error {
	ow, oh := g.plat.OutputSize()
	if ow <= 0 || oh <= 0 {
		return nil
	}
	s := g.r.Scale()
	w, h := fitWidth(ow, oh)*s, g.r.Height
	if w == g.r.Width {
		return nil
	}
	if err := g.plat.Resize(w, h); err != nil {
		return err
	}
	g.r = render.New(w, h, g.gfx)
	g.r.SetViewSize(32 * s)
	if g.world != nil {
		g.r.SetLevel(g.world)
	}
	g.v.setScreen(g.r.Screen, w, h)
	return nil
}

func (g *Game) borderFlat() string {
	if g.mode == game.Commercial {
		return "GRNROCK"
	}
	return "FLOOR7_2"
}
