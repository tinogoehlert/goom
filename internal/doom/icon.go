package doom

import (
	"image"

	"github.com/tinogoehlert/goom/internal/gfx"
)

const iconSize = 256

// iconImage is the cacodemon from the front, or the status bar face in
// IWADs without it (shareware).
func iconImage(g *gfx.Data) *image.NRGBA {
	p := g.Patch("HEADA1")
	if p == nil {
		p = g.Patch("STFST01")
	}
	if p == nil || len(g.Palettes) == 0 {
		return nil
	}
	pal := &g.Palettes[0]
	// Doom pixels are 1.2 times as tall as wide
	scale := min(float64(iconSize)/float64(p.Width), float64(iconSize)/(float64(p.Height)*1.2))
	w, h := int(float64(p.Width)*scale), int(float64(p.Height)*1.2*scale)
	x0, y0 := (iconSize-w)/2, (iconSize-h)/2
	img := image.NewNRGBA(image.Rect(0, 0, iconSize, iconSize))
	for y := range h {
		sy := y * p.Height / h
		for x := range w {
			c, ok := patchPixel(p, x*p.Width/w, sy)
			if !ok {
				continue
			}
			i := img.PixOffset(x0+x, y0+y)
			copy(img.Pix[i:i+3], pal[c][:])
			img.Pix[i+3] = 0xff
		}
	}
	return img
}

func patchPixel(p *gfx.Patch, x, y int) (byte, bool) {
	for _, post := range p.Columns[x] {
		if i := y - post.Top; i >= 0 && i < len(post.Pixels) {
			return post.Pixels[i], true
		}
	}
	return 0, false
}
