package doom

import (
	. "github.com/tinogoehlert/goom/internal/fixed"
	"github.com/tinogoehlert/goom/internal/game"
	"github.com/tinogoehlert/goom/internal/platform"
)

const (
	amWallColor    = 176
	amFloorColor   = 64
	amCeilColor    = 231
	amTeleColor    = 184
	amUnseenColor  = 99
	amPlayerColor  = 4
	amThingColor   = 112
	amBackground   = 0
	amMinScale     = One / 64
	amMaxScale     = One * 4
	amPanPerTic    = 4
	amZoomPerTic   = One + One/50
	amDefaultScale = One / 5
)

type automap struct {
	active  bool
	follow  bool
	scale   Fixed // screen pixels per map unit
	cx, cy  Fixed // map coordinates of the screen center
	panX    int
	panY    int
	zoom    int // -1 out, 1 in
	showAll bool
}

func newAutomap() *automap { return &automap{follow: true, scale: amDefaultScale} }

// key reports whether the key was used.
func (a *automap) key(k platform.Key, down bool) bool {
	if !a.active {
		return false
	}
	set := func(dst *int, val int) {
		if down {
			*dst = val
		} else if *dst == val {
			*dst = 0
		}
	}
	switch k {
	case '=':
		set(&a.zoom, 1)
	case '-':
		set(&a.zoom, -1)
	case platform.KeyWheelUp:
		a.scale = min(Mul(a.scale, One+One/4), amMaxScale)
	case platform.KeyWheelDown:
		a.scale = max(Div(a.scale, One+One/4), amMinScale)
	case platform.KeyLeft:
		if a.follow {
			return false
		}
		set(&a.panX, -1)
	case platform.KeyRight:
		if a.follow {
			return false
		}
		set(&a.panX, 1)
	case platform.KeyUp:
		if a.follow {
			return false
		}
		set(&a.panY, 1)
	case platform.KeyDown:
		if a.follow {
			return false
		}
		set(&a.panY, -1)
	case 'f':
		if down {
			a.follow = !a.follow
		}
	case '0':
		if down {
			a.scale = amDefaultScale
		}
	default:
		return false
	}
	return true
}

func (a *automap) tick(p *game.Player) {
	if !a.active {
		return
	}
	switch a.zoom {
	case 1:
		a.scale = min(Mul(a.scale, amZoomPerTic), amMaxScale)
	case -1:
		a.scale = max(Div(a.scale, amZoomPerTic), amMinScale)
	}
	if a.follow && p.Mo != nil {
		a.cx, a.cy = p.Mo.X, p.Mo.Y
	} else {
		step := Div(Fixed(amPanPerTic)*One, a.scale)
		a.cx += Fixed(a.panX) * step
		a.cy += Fixed(a.panY) * step
	}
}

func (a *automap) toggle(p *game.Player) {
	a.active = !a.active
	a.zoom, a.panX, a.panY = 0, 0, 0
	if p.Mo != nil {
		a.cx, a.cy = p.Mo.X, p.Mo.Y
	}
}

func (a *automap) draw(v *video, w *game.World) {
	viewH := v.height - 32*v.scale
	for i := 0; i < v.width*viewH; i++ {
		v.screen[i] = amBackground
	}
	// scaled for 320 wide, then by the video scale
	s := Fixed(v.scale) * a.scale
	toScreen := func(x, y Fixed) (int, int) {
		sx := v.width/2 + Mul(x-a.cx, s).Int()
		sy := viewH/2 - Mul(y-a.cy, s).Int()
		return sx, sy
	}
	allMap := a.showAll || w.Player.Powers[game.PwAllMap] != 0
	for i := range w.Level.Lines {
		l := &w.Level.Lines[i]
		var c byte
		switch {
		case a.showAll || l.Flags&game.MLMapped != 0:
			if l.Flags&game.MLDontDraw != 0 && !a.showAll {
				continue
			}
			switch {
			case l.BackSector == nil:
				c = amWallColor
			case l.Special == 39 || l.Special == 97:
				c = amTeleColor
			case l.Flags&game.MLSecret != 0:
				c = amWallColor
			case l.BackSector.FloorHeight != l.FrontSector.FloorHeight:
				c = amFloorColor
			case l.BackSector.CeilingHeight != l.FrontSector.CeilingHeight:
				c = amCeilColor
			case a.showAll:
				c = amUnseenColor
			default:
				continue
			}
		case allMap && l.Flags&game.MLDontDraw == 0:
			c = amUnseenColor
		default:
			continue
		}
		x0, y0 := toScreen(l.V1.X, l.V1.Y)
		x1, y1 := toScreen(l.V2.X, l.V2.Y)
		clippedLine(v, x0, y0, x1, y1, v.width, viewH, c)
	}
	if a.showAll {
		w.Mobjs(func(m *game.Mobj) {
			if m.Player == nil {
				drawArrow(v, toScreen, m.X, m.Y, m.Angle, m.Radius, amThingColor, viewH)
			}
		})
	}
	if w.NetGame && w.Deathmatch == 0 {
		// green, gray, brown, red
		colors := [game.MaxPlayers]byte{112, 96, 64, 176}
		for i, p := range w.Players {
			if p != nil && p != w.Player && p.Mo != nil {
				drawArrow(v, toScreen, p.Mo.X, p.Mo.Y, p.Mo.Angle, 16*One, colors[i], viewH)
			}
		}
	}
	if p := w.Player; p.Mo != nil {
		drawArrow(v, toScreen, p.Mo.X, p.Mo.Y, p.Mo.Angle, 16*One, amPlayerColor, viewH)
	}
}

// arrow pointing east, in radius/8
var arrowLines = [][4]int{{-8, 0, 8, 0}, {8, 0, 4, 4}, {8, 0, 4, -4}, {-8, 0, -10, 4}, {-8, 0, -10, -4}, {-5, 0, -7, 4}, {-5, 0, -7, -4}}

func drawArrow(v *video, toScreen func(x, y Fixed) (int, int), x, y Fixed, ang Angle, r Fixed, c byte, viewH int) {
	cos, sin := Cos(ang), Sin(ang)
	unit := r / 8
	pt := func(px, py int) (int, int) {
		fx, fy := Fixed(px)*unit, Fixed(py)*unit
		return toScreen(x+Mul(fx, cos)-Mul(fy, sin), y+Mul(fx, sin)+Mul(fy, cos))
	}
	for _, l := range arrowLines {
		x0, y0 := pt(l[0], l[1])
		x1, y1 := pt(l[2], l[3])
		clippedLine(v, x0, y0, x1, y1, v.width, viewH, c)
	}
}

// clippedLine clips to [0,w)x[0,h) (Cohen-Sutherland).
func clippedLine(v *video, x0, y0, x1, y1, w, h int, c byte) {
	code := func(x, y int) int {
		o := 0
		if x < 0 {
			o |= 1
		} else if x >= w {
			o |= 2
		}
		if y < 0 {
			o |= 4
		} else if y >= h {
			o |= 8
		}
		return o
	}
	c0, c1 := code(x0, y0), code(x1, y1)
	for c0|c1 != 0 {
		if c0&c1 != 0 {
			return
		}
		out := c0
		if out == 0 {
			out = c1
		}
		var x, y int
		dx, dy := int64(x1-x0), int64(y1-y0)
		switch {
		case out&8 != 0:
			y = h - 1
			x = x0 + int(dx*int64(y-y0)/dy)
		case out&4 != 0:
			y = 0
			x = x0 + int(dx*int64(y-y0)/dy)
		case out&2 != 0:
			x = w - 1
			y = y0 + int(dy*int64(x-x0)/dx)
		default:
			x = 0
			y = y0 + int(dy*int64(x-x0)/dx)
		}
		if out == c0 {
			x0, y0, c0 = x, y, code(x, y)
		} else {
			x1, y1, c1 = x, y, code(x, y)
		}
	}
	v.line(x0, y0, x1, y1, c)
}
