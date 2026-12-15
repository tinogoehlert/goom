package render

import (
	. "github.com/tinogoehlert/goom/internal/fixed"
	"github.com/tinogoehlert/goom/internal/gfx"
)

func (r *Renderer) drawColumn(x, yl, yh int, iscale, texMid Fixed, source []byte, colormap []byte) {
	if yh < yl || x < 0 || x >= r.viewWidth || len(source) == 0 {
		return
	}
	yl = max(yl, 0)
	yh = min(yh, r.viewHeight-1)
	frac := texMid + Fixed(yl-r.centerY)*iscale
	h := len(source)
	dest := r.ylookup[yl] + r.columnOfs[x]
	screen := r.Screen
	if h&(h-1) == 0 {
		mask := h - 1
		for y := yl; y <= yh; y++ {
			screen[dest] = colormap[source[int(frac>>FracBits)&mask]]
			dest += r.Width
			frac += iscale
		}
		return
	}
	hf := Int(h)
	frac %= hf
	if frac < 0 {
		frac += hf
	}
	for y := yl; y <= yh; y++ {
		screen[dest] = colormap[source[frac>>FracBits]]
		dest += r.Width
		frac += iscale
		for frac >= hf {
			frac -= hf
		}
	}
}

func (r *Renderer) drawPost(x, yl, yh int, iscale, texMid Fixed, source []byte, colormap []byte) {
	if colormap == nil {
		r.drawFuzzColumn(x, yl, yh)
		return
	}
	frac := texMid + Fixed(yl-r.centerY)*iscale
	dest := r.ylookup[yl] + r.columnOfs[x]
	n := len(source) - 1
	for y := yl; y <= yh; y++ {
		i := int(frac >> FracBits)
		if i > n {
			i = n
		} else if i < 0 {
			i = 0
		}
		r.Screen[dest] = colormap[source[i]]
		dest += r.Width
		frac += iscale
	}
}

// spectre fuzz: -1 row above, 1 row below
var fuzzOffsets = func() []int {
	f := make([]int, 64)
	seed := uint32(0x2545f491)
	for i := range f {
		seed ^= seed << 13
		seed ^= seed >> 17
		seed ^= seed << 5
		if seed&3 == 0 {
			f[i] = -1
		} else {
			f[i] = 1
		}
	}
	return f
}()

func (r *Renderer) drawFuzzColumn(x, yl, yh int) {
	yl = max(yl, 1)
	yh = min(yh, r.viewHeight-2)
	if yh < yl {
		return
	}
	cm := r.colormaps[6]
	dest := r.ylookup[yl] + r.columnOfs[x]
	for y := yl; y <= yh; y++ {
		r.Screen[dest] = cm[r.Screen[dest+fuzzOffsets[r.fuzzPos]*r.Width]]
		r.fuzzPos = (r.fuzzPos + 1) % len(fuzzOffsets)
		dest += r.Width
	}
}

func (r *Renderer) drawSpan(y, x1, x2 int, xfrac, yfrac, xstep, ystep Fixed, source, colormap []byte) {
	x1 = max(x1, 0)
	x2 = min(x2, r.viewWidth-1)
	dest := r.ylookup[y] + r.columnOfs[x1]
	for x := x1; x <= x2; x++ {
		spot := int((yfrac>>(16-6))&(63*64)) + int((xfrac>>16)&63)
		r.Screen[dest] = colormap[source[spot]]
		dest++
		xfrac += xstep
		yfrac += ystep
	}
}

type maskedClip struct {
	top, bottom []int16
	base        int
}

// drawMaskedColumn puts texMid at topScreen.
func (r *Renderer) drawMaskedColumn(x int, posts []gfx.Post, topScreen, scale, iscale, texMid Fixed, colormap []byte, mc *maskedClip) {
	ceil := int(mc.top[x-mc.base])
	floor := int(mc.bottom[x-mc.base])
	for _, p := range posts {
		ts := int64(topScreen) + int64(scale)*int64(p.Top)
		bs := ts + int64(scale)*int64(len(p.Pixels))
		yl := int((ts + int64(One) - 1) >> FracBits)
		yh := int((bs - 1) >> FracBits)
		if yh >= floor {
			yh = floor - 1
		}
		if yl <= ceil {
			yl = ceil + 1
		}
		yl = max(yl, 0)
		yh = min(yh, r.viewHeight-1)
		if yl <= yh {
			r.drawPost(x, yl, yh, iscale, texMid-Int(p.Top), p.Pixels, colormap)
		}
	}
}
