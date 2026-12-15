package doom

import (
	"fmt"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	. "github.com/tinogoehlert/goom/internal/fixed"
	"github.com/tinogoehlert/goom/internal/game"
	"github.com/tinogoehlert/goom/internal/gfx"
	"github.com/tinogoehlert/goom/internal/render"
	"github.com/tinogoehlert/goom/internal/wad"
)

type labelExt struct{ attached, tics int }

func (e *labelExt) Attach(*game.World) { e.attached++ }
func (e *labelExt) Tic(*game.World)    { e.tics++ }
func (e *labelExt) Close()             {}
func (e *labelExt) Label(mo *game.Mobj) string {
	if mo.Tag == "" {
		return ""
	}
	return "shop/web-65449c76fc-rsh5m"
}

func TestAimLabel(t *testing.T) {
	path := filepath.Join("..", "..", "data", "DOOM1.WAD")
	if _, err := os.Stat(path); err != nil {
		t.Skip("no IWAD")
	}
	a, _ := wad.Open(path)
	gd, _ := gfx.Load(a)
	for _, dist := range []int{90, 200, 450} {
		w, err := game.NewWorld(a, gd, game.SinglePlayer(game.DetectMode(a), 1, 1, game.SkillMedium, nil, game.Flags{}), nil)
		if err != nil {
			t.Fatal(err)
		}
		ext := &labelExt{}
		r := render.New(960, 600, gd)
		r.SetViewSize(32 * r.Scale())
		g := &Game{opts: Options{Extensions: []Extension{ext}}, world: w, player: w.Player,
			r: r, v: newVideo(r.Screen, 960, 600, gd), am: newAutomap()}
		g.attachExtensions()
		g.ticExtensions()

		p := w.Player.Mo
		x, y := p.X+Fixed(dist)*Cos(p.Angle), p.Y+Fixed(dist)*Sin(p.Angle)
		imp := w.SpawnMobj(x, y, game.OnFloorZ, game.TypeByName("TROOP"))
		imp.Angle = p.Angle + Ang180
		g.updateAimLabel()
		if g.aimLabel != "" {
			t.Fatalf("label for an untagged monster: %q", g.aimLabel)
		}
		imp.Tag = "uid"
		g.updateAimLabel()
		if g.aimLabel == "" || g.aimMo != imp {
			t.Fatal("no label for the tagged monster")
		}
		if ext.attached != 1 || ext.tics != 1 {
			t.Errorf("hooks: %+v", ext)
		}
		r.SetLevel(w)
		r.RenderView(render.PlayerView(w.Player))
		before := append([]byte(nil), r.Screen...)
		g.drawAimLabel()
		// the label is drawn above the monster, not across the crosshair
		minY, maxY, changed := 600, -1, 0
		for i := range r.Screen {
			if r.Screen[i] != before[i] {
				changed++
				minY, maxY = min(minY, i/960), max(maxY, i/960)
			}
		}
		_, top, _, _ := r.Project(imp.X, imp.Y, imp.Z+imp.Height)
		if changed == 0 || maxY >= max(top, 40) || maxY >= 600*84/200 {
			t.Errorf("dist %d: label rows %d-%d, monster top %d", dist, minY, maxY, top)
		}
		t.Logf("dist %d: label height %d px, monster top at %d", dist, maxY-minY+1, top)
		if out := os.Getenv("GOOM_SHOT_DIR"); out != "" {
			pal := make(color.Palette, 256)
			for i, c := range gd.Palettes[0] {
				pal[i] = color.RGBA{c[0], c[1], c[2], 255}
			}
			img := image.NewPaletted(image.Rect(0, 0, 960, 600), pal)
			copy(img.Pix, r.Screen)
			f, _ := os.Create(filepath.Join(out, fmt.Sprintf("aimlabel%d.png", dist)))
			png.Encode(f, img)
			f.Close()
		}
	}
}
