package doom

import (
	"image"
	"image/color"
	"image/png"
	"os"
	"strconv"
	"strings"

	"github.com/tinogoehlert/goom/internal/platform"
)

func (g *Game) screenshot(name string, pal int) error {
	p := make(color.Palette, 256)
	for i, c := range gammaCorrect((*[256][3]byte)(&g.gfx.Palettes[pal]), g.settings.Gamma) {
		p[i] = color.RGBA{c[0], c[1], c[2], 255}
	}
	img := image.NewPaletted(image.Rect(0, 0, g.r.Width, g.r.Height), p)
	copy(img.Pix, g.r.Screen)
	f, err := os.Create(name)
	if err != nil {
		return err
	}
	defer f.Close()
	return png.Encode(f, img)
}

var scriptKeyNames = map[string]platform.Key{
	"up": platform.KeyUp, "down": platform.KeyDown, "left": platform.KeyLeft, "right": platform.KeyRight,
	"enter": platform.KeyEnter, "esc": platform.KeyEscape, "tab": platform.KeyTab, "ctrl": platform.KeyCtrl,
	"space": ' ', "f1": platform.KeyF1, "f2": platform.KeyF2, "f3": platform.KeyF3,
	"f6": platform.KeyF6, "f9": platform.KeyF9, "f11": platform.KeyF11, "bksp": platform.KeyBackspace,
	"pada": platform.KeyPadA, "padb": platform.KeyPadB, "paddown": platform.KeyPadDown, "padstart": platform.KeyPadStart, "padrt": platform.KeyPadRT, "y": 'y',
}

// scriptedKeys replays Options.Keys, "tic:key[+hold tics],...".
func (g *Game) scriptedKeys() {
	if g.opts.Keys == "" {
		return
	}
	for _, item := range strings.Split(g.opts.Keys, ",") {
		at, key, ok := strings.Cut(item, ":")
		if !ok {
			continue
		}
		tic, _ := strconv.Atoi(at)
		hold := 1
		if k, h, ok := strings.Cut(key, "+"); ok {
			key = k
			hold, _ = strconv.Atoi(h)
		}
		k, ok := scriptKeyNames[key]
		if !ok && len(key) == 1 {
			k = platform.Key(key[0])
		}
		switch g.tics {
		case tic:
			var ch rune
			if k < 127 {
				ch = rune(k)
			}
			g.event(platform.Event{Type: platform.EvKeyDown, Key: k, Char: ch})
		case tic + hold:
			g.event(platform.Event{Type: platform.EvKeyUp, Key: k})
		}
	}
}
