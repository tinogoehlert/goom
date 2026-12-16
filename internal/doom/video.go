package doom

import (
	"fmt"
	"strings"

	"github.com/tinogoehlert/goom/internal/fixed"
	"github.com/tinogoehlert/goom/internal/gfx"
)

// video draws 2D graphics in virtual 320x200 coordinates, centered on
// wider screens.
type video struct {
	screen []byte
	width  int
	height int
	scale  int
	xoff   int // screen pixels left of the 320 wide area
	gfx    *gfx.Data
	font   [64]*gfx.Patch // '!' .. '`' from STCFN
}

func newVideo(screen []byte, width, height int, g *gfx.Data) *video {
	v := &video{gfx: g}
	v.setScreen(screen, width, height)
	for i := range v.font {
		v.font[i] = g.Patch(fmt.Sprintf("STCFN%03d", i+'!'))
	}
	return v
}

func (v *video) setScreen(screen []byte, width, height int) {
	v.screen, v.width, v.height = screen, width, height
	v.scale = height / 200
	v.xoff = (width - 320*v.scale) / 2
}

func (v *video) clear() { clear(v.screen) }

func (v *video) patch(x, y int, p *gfx.Patch) { v.patchExt(x, y, p, false, nil) }

func (v *video) patchExt(x, y int, p *gfx.Patch, flip bool, cmap *[256]byte) {
	if p == nil {
		return
	}
	x -= p.LeftOff
	y -= p.TopOff
	s := v.scale
	for col := 0; col < p.Width; col++ {
		src := col
		if flip {
			src = p.Width - 1 - col
		}
		for sx := 0; sx < s; sx++ {
			dx := v.xoff + (x+col)*s + sx
			if dx < 0 || dx >= v.width {
				continue
			}
			for _, post := range p.Columns[src] {
				for i, c := range post.Pixels {
					if cmap != nil {
						c = cmap[c]
					}
					base := (y + post.Top + i) * s
					for sy := 0; sy < s; sy++ {
						dy := base + sy
						if dy >= 0 && dy < v.height {
							v.screen[dy*v.width+dx] = c
						}
					}
				}
			}
		}
	}
}

func (v *video) named(x, y int, name string) { v.patch(x, y, v.gfx.Patch(name)) }

func (v *video) patchSize(name string) (int, int) {
	if p := v.gfx.Patch(name); p != nil {
		return p.Width, p.Height
	}
	return 0, 0
}

func (v *video) flatFill(name string) { v.flatRect(name, 0, 0, v.width, v.height) }

// flatRect tiles a 64x64 flat over screen pixels [x0,x1)x[y0,y1).
func (v *video) flatRect(name string, x0, y0, x1, y1 int) {
	n := v.gfx.FlatNumFor(name)
	if n < 0 {
		return
	}
	flat := v.gfx.Flats[n]
	s := v.scale
	for y := y0; y < y1; y++ {
		row := v.screen[y*v.width:]
		fy := (y / s) & 63
		for x := x0; x < x1; x++ {
			row[x] = flat[fy*64+(x/s)&63]
		}
	}
}

func (v *video) darken(level int) {
	cm := &v.gfx.Colormaps[level]
	for i, c := range v.screen {
		v.screen[i] = cm[c]
	}
}

func (v *video) glyph(c rune) *gfx.Patch {
	c = []rune(strings.ToUpper(string(c)))[0]
	if c < '!' || c >= '!'+64 {
		return nil
	}
	return v.font[c-'!']
}

func (v *video) text(x, y int, s string) {
	cx := x
	for _, c := range s {
		if c == '\n' {
			cx = x
			y += 11
			continue
		}
		g := v.glyph(c)
		if g == nil {
			cx += 4
			continue
		}
		if cx+g.Width > 320 {
			continue
		}
		v.patch(cx, y, g)
		cx += g.Width
	}
}

// textWidth is the widest line of s.
func (v *video) textWidth(s string) int {
	best := 0
	for _, line := range strings.Split(s, "\n") {
		w := 0
		for _, c := range line {
			if g := v.glyph(c); g != nil {
				w += g.Width
			} else {
				w += 4
			}
		}
		best = max(best, w)
	}
	return best
}

// textScaled draws at screen pixels: centered on cx, bottom at by, f pixels per font pixel.
func (v *video) textScaled(cx, by int, s string, f fixed.Fixed) {
	if f <= 0 {
		return
	}
	w := int(int64(v.textWidth(s)) * int64(f) >> fixed.FracBits)
	x0 := min(max(cx-w/2, 0), v.width-w)
	v.textAt(x0, by-int(int64(8)*int64(f)>>fixed.FracBits), s, f)
}

// textLarge draws at virtual coordinates in double size, matching the menu font.
func (v *video) textLarge(x, y int, s string) {
	v.textAt(x*v.scale, y*v.scale, s, fixed.Fixed(2*v.scale)<<fixed.FracBits)
}

func (v *video) textAt(x0, top int, s string, f fixed.Fixed) {
	pen := 0 // in font pixels
	for _, c := range s {
		g := v.glyph(c)
		if g == nil {
			pen += 4
			continue
		}
		gx := x0 + int(int64(pen)*int64(f)>>fixed.FracBits)
		gw := int(int64(g.Width) * int64(f) >> fixed.FracBits)
		for dx := 0; dx < gw; dx++ {
			sx := gx + dx
			if sx < 0 || sx >= v.width {
				continue
			}
			col := int(int64(dx) << fixed.FracBits / int64(f))
			if col >= g.Width {
				col = g.Width - 1
			}
			for _, post := range g.Columns[col] {
				y0 := top + int(int64(post.Top)*int64(f)>>fixed.FracBits)
				y1 := top + int(int64(post.Top+len(post.Pixels))*int64(f)>>fixed.FracBits)
				for sy := max(y0, 0); sy < y1 && sy < v.height; sy++ {
					i := int(int64(sy-top)<<fixed.FracBits/int64(f)) - post.Top
					if i < 0 || i >= len(post.Pixels) {
						continue
					}
					v.screen[sy*v.width+sx] = post.Pixels[i]
				}
			}
		}
		pen += g.Width
	}
}

func (v *video) textCentered(s string) {
	lines := strings.Split(s, "\n")
	y := 100 - len(lines)*11/2
	for _, l := range lines {
		v.text(160-v.textWidth(l)/2, y, l)
		y += 11
	}
}

// line takes screen pixels.
func (v *video) line(x0, y0, x1, y1 int, c byte) {
	dx, dy := abs(x1-x0), -abs(y1-y0)
	sx, sy := 1, 1
	if x0 > x1 {
		sx = -1
	}
	if y0 > y1 {
		sy = -1
	}
	err := dx + dy
	for {
		if x0 >= 0 && x0 < v.width && y0 >= 0 && y0 < v.height {
			v.screen[y0*v.width+x0] = c
		}
		if x0 == x1 && y0 == y1 {
			return
		}
		e2 := 2 * err
		if e2 >= dy {
			err += dy
			x0 += sx
		}
		if e2 <= dx {
			err += dx
			y0 += sy
		}
	}
}

func abs(v int) int {
	if v < 0 {
		return -v
	}
	return v
}
