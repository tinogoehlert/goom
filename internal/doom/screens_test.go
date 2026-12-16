package doom

import (
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"github.com/tinogoehlert/goom/internal/game"
	"github.com/tinogoehlert/goom/internal/gfx"
	"github.com/tinogoehlert/goom/internal/wad"
)

func TestScreens(t *testing.T) {
	path := filepath.Join("..", "..", "data", "DOOM1.WAD")
	if _, err := os.Stat(path); err != nil {
		t.Skip("no IWAD")
	}
	a, _ := wad.Open(path)
	g, err := gfx.Load(a)
	if err != nil {
		t.Fatal(err)
	}
	screen := make([]byte, 640*400)
	v := newVideo(screen, 640, 400, g)
	snd := newSounds(nil, a)
	out := os.Getenv("GOOM_SHOT_DIR")
	save := func(name string) {
		if out == "" {
			return
		}
		pal := make(color.Palette, 256)
		for i, c := range g.Palettes[0] {
			pal[i] = color.RGBA{c[0], c[1], c[2], 255}
		}
		img := image.NewPaletted(image.Rect(0, 0, 640, 400), pal)
		copy(img.Pix, screen)
		f, _ := os.Create(filepath.Join(out, name))
		png.Encode(f, img)
		f.Close()
	}
	in := newIntermission(v, snd, levelStats{mode: game.Shareware, episode: 1, hasNext: true,
		lastPic: "WILV02", nextPic: "WILV03", par: defaultPar(game.Shareware, 1, 3),
		kills: 10, totalKills: 20, items: 3, totalItems: 4, secret: 1, totalSecret: 3, tics: 35 * 75})
	for i := 0; i < 400; i++ {
		in.tick(false)
	}
	in.draw()
	save("inter1.png")
	in.tick(true)
	in.draw()
	save("inter2.png")
	f := newFinale(v, snd, game.Shareware, 1, 8)
	for i := 0; i < 2000; i++ {
		f.tick(false)
	}
	f.draw()
	save("finale.png")
}
