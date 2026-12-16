package render

import (
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"github.com/tinogoehlert/goom/internal/fixed"
	"github.com/tinogoehlert/goom/internal/game"
	"github.com/tinogoehlert/goom/internal/gfx"
	"github.com/tinogoehlert/goom/internal/wad"
)

func loadWorld(t *testing.T, mapNum int) (*gfx.Data, *game.World) {
	t.Helper()
	path := filepath.Join("..", "..", "data", "DOOM1.WAD")
	if _, err := os.Stat(path); err != nil {
		t.Skip("no IWAD in data/")
	}
	a, err := wad.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	g, err := gfx.Load(a)
	if err != nil {
		t.Fatal(err)
	}
	w, err := game.NewWorld(a, g, game.SinglePlayer(game.DetectMode(a), 1, mapNum, game.SkillMedium, nil, game.Flags{}), nil)
	if err != nil {
		t.Fatal(err)
	}
	return g, w
}

func TestRenderAllMaps(t *testing.T) {
	for m := 1; m <= 9; m++ {
		g, w := loadWorld(t, m)
		r := New(640, 400, g)
		r.SetViewSize(32 * r.Scale())
		r.SetLevel(w)
		for i := 0; i < 70; i++ {
			w.Tick(game.TicCmd{Forward: 0x19})
			if i%10 == 0 {
				w.Player.Mo.Angle += 0x10000000
			}
			r.RenderView(PlayerView(w.Player))
		}
		if out := os.Getenv("GOOM_SHOT_DIR"); out != "" {
			writePNG(t, filepath.Join(out, w.MapName()+".png"), r, g)
		}
	}
}

func writePNG(t *testing.T, name string, r *Renderer, g *gfx.Data) {
	pal := make(color.Palette, 256)
	for i := range pal {
		c := g.Palettes[0][i]
		pal[i] = color.RGBA{c[0], c[1], c[2], 255}
	}
	img := image.NewPaletted(image.Rect(0, 0, r.Width, r.Height), pal)
	copy(img.Pix, r.Screen)
	f, err := os.Create(name)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	png.Encode(f, img)
}

func TestRenderStart(t *testing.T) {
	g, w := loadWorld(t, 1)
	r := New(640, 400, g)
	r.SetViewSize(32 * r.Scale())
	r.SetLevel(w)
	out := os.Getenv("GOOM_SHOT_DIR")
	for i, ang := range []uint32{0, 0x40000000, 0x80000000, 0xc0000000} {
		w.Tick(game.TicCmd{})
		v := PlayerView(w.Player)
		v.Angle += fixed.Angle(ang)
		r.RenderView(v)
		if out != "" {
			writePNG(t, filepath.Join(out, "start"+string(rune('0'+i))+".png"), r, g)
		}
	}
}

func BenchmarkRenderE1M1(b *testing.B) {
	t := &testing.T{}
	g, w := loadWorld(t, 1)
	r := New(960, 600, g)
	r.SetViewSize(32 * r.Scale())
	r.SetLevel(w)
	w.Tick(game.TicCmd{})
	v := PlayerView(w.Player)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		v.Angle += 0x1000000
		r.RenderView(v)
	}
}

// TestRenderGrazingWalls looks along walls from very close by; grazing
// angles once indexed past the tangent table.
func TestRenderGrazingWalls(t *testing.T) {
	g, w := loadWorld(t, 1)
	for _, width := range []int{320, 560} { // 4:3 and 21:9
		r := New(width, 200, g)
		r.SetViewSize(32)
		r.SetLevel(w)
		grazeWalls(r, w)
	}
}

func grazeWalls(r *Renderer, w *game.World) {
	for i := range w.Level.Lines {
		l := &w.Level.Lines[i]
		base := fixed.PointToAngle2(l.V1.X, l.V1.Y, l.V2.X, l.V2.Y)
		length := fixed.ApproxDistance(l.Dx, l.Dy)
		if length < 8*fixed.One {
			continue
		}
		for _, along := range []fixed.Fixed{fixed.One / 8, fixed.One / 2, fixed.One * 7 / 8} {
			for _, dist := range []fixed.Fixed{fixed.One / 4, 2 * fixed.One} {
				// a point dist units in front of the wall (to its right)
				px := l.V1.X + fixed.Mul(l.Dx, along) + fixed.Div(fixed.Mul(l.Dy, dist), length)
				py := l.V1.Y + fixed.Mul(l.Dy, along) - fixed.Div(fixed.Mul(l.Dx, dist), length)
				ss := w.Level.PointInSubsector(px, py)
				if ss.Sector != l.FrontSector {
					continue
				}
				for a := 0; a < 16; a++ {
					v := PlayerView(w.Player)
					v.X, v.Y = px, py
					v.Z = ss.Sector.FloorHeight + 41*fixed.One
					v.Angle = base + fixed.Angle(a)<<28
					r.RenderView(v)
				}
			}
		}
	}
}
