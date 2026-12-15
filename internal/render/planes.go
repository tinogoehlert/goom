package render

import (
	. "github.com/tinogoehlert/goom/internal/fixed"
)

const planeUnset = 0xffff

// visPlane is a floor or ceiling area with one height, flat and light.
// top/bottom are indexed by x+1 for guard entries at both ends.
type visPlane struct {
	height     Fixed
	picnum     int
	lightLevel int
	minx, maxx int
	top        []uint16
	bottom     []uint16
}

func (r *Renderer) newPlane() *visPlane {
	var p *visPlane
	if len(r.visPlanes) < len(r.planePool) {
		p = r.planePool[len(r.visPlanes)]
	} else {
		p = &visPlane{top: make([]uint16, r.Width+2), bottom: make([]uint16, r.Width+2)}
		r.planePool = append(r.planePool, p)
	}
	for i := range p.top {
		p.top[i] = planeUnset
	}
	r.visPlanes = append(r.visPlanes, p)
	return p
}

func (r *Renderer) clearPlanes() {
	for i := range r.viewWidth {
		r.floorClip[i] = int16(r.viewHeight)
		r.ceilingClip[i] = -1
	}
	r.visPlanes = r.visPlanes[:0]
	r.lastOpening = 0
	for i := range r.cachedHeight {
		r.cachedHeight[i] = 0
	}
	angle := r.viewAngle - Ang90
	r.baseXScale = Div(Cos(angle), r.centerXFrac)
	r.baseYScale = -Div(Sin(angle), r.centerXFrac)
}

func (r *Renderer) findPlane(height Fixed, picnum, lightLevel int) *visPlane {
	if picnum == r.skyFlat {
		height, lightLevel = 0, 0
	}
	for _, p := range r.visPlanes {
		if p.height == height && p.picnum == picnum && p.lightLevel == lightLevel {
			return p
		}
	}
	p := r.newPlane()
	p.height, p.picnum, p.lightLevel = height, picnum, lightLevel
	p.minx, p.maxx = r.Width, -1
	return p
}

func (r *Renderer) checkPlane(pl *visPlane, start, stop int) *visPlane {
	var intrl, intrh, unionl, unionh int
	if start < pl.minx {
		intrl, unionl = pl.minx, start
	} else {
		unionl, intrl = pl.minx, start
	}
	if stop > pl.maxx {
		intrh, unionh = pl.maxx, stop
	} else {
		unionh, intrh = pl.maxx, stop
	}
	x := intrl
	for ; x <= intrh; x++ {
		if pl.top[x+1] != planeUnset {
			break
		}
	}
	if x > intrh {
		pl.minx, pl.maxx = unionl, unionh
		return pl
	}
	np := r.newPlane()
	np.height, np.picnum, np.lightLevel = pl.height, pl.picnum, pl.lightLevel
	np.minx, np.maxx = start, stop
	return np
}

func (r *Renderer) mapPlane(y, x1, x2 int, source []byte) {
	if x2 < x1 || y < 0 || y >= r.viewHeight {
		return
	}
	var distance, xstep, ystep Fixed
	if r.planeHeight != r.cachedHeight[y] {
		r.cachedHeight[y] = r.planeHeight
		distance = Mul(r.planeHeight, r.yslope[y])
		r.cachedDist[y] = distance
		xstep = Mul(distance, r.baseXScale)
		ystep = Mul(distance, r.baseYScale)
		r.cachedXStep[y], r.cachedYStep[y] = xstep, ystep
	} else {
		distance, xstep, ystep = r.cachedDist[y], r.cachedXStep[y], r.cachedYStep[y]
	}
	length := Mul(distance, r.distScale[x1])
	angle := r.viewAngle + r.xToViewAngle[x1]
	xfrac := r.viewX_ + Mul(Cos(angle), length)
	yfrac := -r.viewY_ - Mul(Sin(angle), length)
	colormap := r.fixedColormap
	if colormap == nil {
		// distance overflows for high planes near the horizon
		idx := min(max(int(distance>>lightZShift), 0), maxLightZ-1)
		colormap = r.planeZLight[idx]
	}
	r.drawSpan(y, x1, x2, xfrac, yfrac, xstep, ystep, source, colormap)
}

func (r *Renderer) makeSpans(x int, t1, b1, t2, b2 int, source []byte) {
	for t1 < t2 && t1 <= b1 {
		r.mapPlane(t1, r.spanStart[t1], x-1, source)
		t1++
	}
	for b1 > b2 && b1 >= t1 {
		r.mapPlane(b1, r.spanStart[b1], x-1, source)
		b1--
	}
	for t2 < t1 && t2 <= b2 {
		r.spanStart[t2] = x
		t2++
	}
	for b2 > b1 && b2 >= t2 {
		r.spanStart[b2] = x
		b2--
	}
}

func (r *Renderer) drawPlanes() {
	for _, pl := range r.visPlanes {
		if pl.minx > pl.maxx {
			continue
		}
		if pl.picnum == r.skyFlat {
			r.drawSky(pl)
			continue
		}
		source := r.gfx.Flats[r.gfx.FlatTrans[pl.picnum]]
		r.planeHeight = Abs(pl.height - r.viewZ)
		light := r.lightIndex(pl.lightLevel)
		r.planeZLight = r.zLight[light][:]
		pl.top[pl.maxx+2] = planeUnset
		pl.top[pl.minx] = planeUnset
		stop := pl.maxx + 1
		for x := pl.minx; x <= stop; x++ {
			r.makeSpans(x,
				planeVal(pl.top[x]), int(pl.bottom[x]),
				planeVal(pl.top[x+1]), int(pl.bottom[x+1]), source)
		}
	}
}

func planeVal(v uint16) int {
	if v == planeUnset {
		return 0x7fff
	}
	return int(v)
}

func (r *Renderer) drawSky(pl *visPlane) {
	tex := r.gfx.Textures[r.gfx.TextureTrans[r.skyTexture]]
	iscale := r.pspriteIScale
	colormap := r.colormaps[0]
	if r.fixedColormap != nil && r.world != nil && r.world.InvulnerabilitySky() {
		colormap = r.fixedColormap
	}
	for x := pl.minx; x <= pl.maxx; x++ {
		yl := planeVal(pl.top[x+1])
		yh := int(pl.bottom[x+1])
		if yl <= yh {
			angle := (r.viewAngle + r.xToViewAngle[x]) >> 22
			r.drawColumn(x, yl, yh, iscale, Int(100), tex.Column(int(angle)), colormap)
		}
	}
}
