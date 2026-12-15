package render

import (
	"sort"

	. "github.com/tinogoehlert/goom/internal/fixed"
	"github.com/tinogoehlert/goom/internal/game"
	"github.com/tinogoehlert/goom/internal/gfx"
)

const minZ = One * 4

type visSprite struct {
	x1, x2    int
	gx, gy    Fixed
	gz, gzt   Fixed
	startFrac Fixed
	scale     Fixed
	xiscale   Fixed
	texMid    Fixed
	patch     *gfx.Patch
	colormap  []byte // nil = shadow
}

func (r *Renderer) spriteFrame(sprite, frame int) *gfx.SpriteFrame {
	if sprite < 0 || sprite >= len(game.SpriteNames) {
		return nil
	}
	frames := r.gfx.Sprites[game.SpriteNames[sprite]]
	f := frame & game.FFFrameMask
	if f >= len(frames) {
		return nil
	}
	return &frames[f]
}

func (r *Renderer) addSprites(sec *game.Sector) {
	if sec.RenderValid == r.validCount {
		return
	}
	sec.RenderValid = r.validCount
	lights := &r.scaleLight[r.lightIndex(sec.LightLevel)]
	for th := sec.ThingList; th != nil; th = th.SNext {
		r.projectSprite(th, lights)
	}
}

func (r *Renderer) projectSprite(th *game.Mobj, lights *[maxLightScale][]byte) {
	trx := th.X - r.viewX_
	try := th.Y - r.viewY_
	gxt := Mul(trx, r.viewCos)
	gyt := -Mul(try, r.viewSin)
	tz := gxt - gyt
	if tz < minZ {
		return
	}
	xscale := Div(r.projection, tz)
	gxt = -Mul(trx, r.viewSin)
	gyt = Mul(try, r.viewCos)
	tx := -(gyt + gxt)
	if Abs(tx) > tz<<2 {
		return
	}
	fr := r.spriteFrame(th.Sprite, th.Frame)
	if fr == nil {
		return
	}
	rot := 0
	if fr.Rotate {
		ang := r.pointToAngle(th.X, th.Y)
		rot = int((ang - th.Angle + Angle(Ang45/2)*9) >> 29)
	}
	lump := fr.Lump[rot]
	if lump < 0 {
		return
	}
	flip := fr.Flip[rot]
	patch := r.gfx.SpritePatches[lump]

	tx -= Int(patch.LeftOff)
	x1 := int((r.centerXFrac + Mul(tx, xscale)) >> FracBits)
	if x1 > r.viewWidth {
		return
	}
	tx += Int(patch.Width)
	x2 := int((r.centerXFrac+Mul(tx, xscale))>>FracBits) - 1
	if x2 < 0 {
		return
	}
	vis := visSprite{
		scale: xscale,
		gx:    th.X, gy: th.Y, gz: th.Z,
		gzt:   th.Z + Int(patch.TopOff),
		x1:    max(x1, 0),
		x2:    min(x2, r.viewWidth-1),
		patch: patch,
	}
	vis.texMid = vis.gzt - r.viewZ
	iscale := Div(One, xscale)
	if flip {
		vis.startFrac = Int(patch.Width) - 1
		vis.xiscale = -iscale
	} else {
		vis.xiscale = iscale
	}
	if vis.x1 > x1 {
		vis.startFrac += vis.xiscale * Fixed(vis.x1-x1)
	}
	switch {
	case th.Flags&game.MFShadow != 0:
		vis.colormap = nil
	case r.fixedColormap != nil:
		vis.colormap = r.fixedColormap
	case th.Frame&game.FFFullBright != 0:
		vis.colormap = r.colormaps[0]
	default:
		idx := min(int(xscale>>lightScaleShift), maxLightScale-1)
		vis.colormap = lights[idx]
	}
	if th.Translation > 0 && vis.colormap != nil {
		vis.colormap = r.translate(vis.colormap, th.Translation)
	}
	r.visSprites = append(r.visSprites, vis)
}

// translate recolors the green player ramp (0x70-0x7f) for other players.
func (r *Renderer) translate(cm []byte, t int) []byte {
	base := [...]byte{0x70, 0x60, 0x40, 0x20}[t&3]
	if r.transUsed == len(r.transPool) {
		r.transPool = append(r.transPool, make([]byte, 256))
	}
	out := r.transPool[r.transUsed]
	r.transUsed++
	for i := range out {
		c := byte(i)
		if c >= 0x70 && c <= 0x7f {
			c = base + c&0xf
		}
		out[i] = cm[c]
	}
	return out
}

func (r *Renderer) drawVisSprite(vis *visSprite, mc *maskedClip) {
	iscale := Abs(vis.xiscale)
	frac := vis.startFrac
	topScreen := r.centerYFrac - Mul(vis.texMid, vis.scale)
	for x := vis.x1; x <= vis.x2; x++ {
		col := int(frac >> FracBits)
		if col >= 0 && col < vis.patch.Width {
			r.drawMaskedColumn(x, vis.patch.Columns[col], topScreen, vis.scale, iscale, vis.texMid, vis.colormap, mc)
		}
		frac += vis.xiscale
	}
}

func (r *Renderer) drawSprite(spr *visSprite) {
	n := spr.x2 - spr.x1 + 1
	if n <= 0 {
		return
	}
	clipBot := make([]int16, n)
	clipTop := make([]int16, n)
	for i := range n {
		clipBot[i], clipTop[i] = -2, -2
	}
	for i := len(r.drawSegs) - 1; i >= 0; i-- {
		ds := &r.drawSegs[i]
		if ds.x1 > spr.x2 || ds.x2 < spr.x1 || (ds.silhouette == 0 && ds.maskedCols == nil) {
			continue
		}
		r1 := max(ds.x1, spr.x1)
		r2 := min(ds.x2, spr.x2)
		lowScale, scale := ds.scale1, ds.scale2
		if ds.scale1 > ds.scale2 {
			lowScale, scale = ds.scale2, ds.scale1
		}
		if scale < spr.scale || (lowScale < spr.scale && !pointOnSegSide(spr.gx, spr.gy, ds.curline)) {
			if ds.maskedCols != nil {
				r.renderMaskedSegRange(ds, r1, r2)
			}
			continue
		}
		sil := ds.silhouette
		if spr.gz >= ds.bsilHeight {
			sil &^= silBottom
		}
		if spr.gzt <= ds.tsilHeight {
			sil &^= silTop
		}
		for x := r1; x <= r2; x++ {
			if sil&silBottom != 0 && clipBot[x-spr.x1] == -2 {
				clipBot[x-spr.x1] = ds.sprBottomClip[x-ds.x1]
			}
			if sil&silTop != 0 && clipTop[x-spr.x1] == -2 {
				clipTop[x-spr.x1] = ds.sprTopClip[x-ds.x1]
			}
		}
	}
	for i := range n {
		if clipBot[i] == -2 {
			clipBot[i] = int16(r.viewHeight)
		}
		if clipTop[i] == -2 {
			clipTop[i] = -1
		}
	}
	r.drawVisSprite(spr, &maskedClip{top: clipTop, bottom: clipBot, base: spr.x1})
}

func (r *Renderer) drawMasked(p *game.Player) {
	sort.SliceStable(r.visSprites, func(i, j int) bool {
		return r.visSprites[i].scale < r.visSprites[j].scale
	})
	for i := range r.visSprites {
		r.drawSprite(&r.visSprites[i])
	}
	for i := len(r.drawSegs) - 1; i >= 0; i-- {
		ds := &r.drawSegs[i]
		if ds.maskedCols != nil {
			r.renderMaskedSegRange(ds, ds.x1, ds.x2)
		}
	}
	if p != nil {
		r.drawPlayerSprites(p)
	}
}

func (r *Renderer) drawPlayerSprites(p *game.Player) {
	if p.Mo == nil || p.Mo.Subsector == nil {
		return
	}
	lights := &r.scaleLight[r.lightIndex(p.Mo.Subsector.Sector.LightLevel)]
	mc := &maskedClip{top: r.negOneArray, bottom: r.screenHeightArray}
	for i := range p.PSprites {
		psp := &p.PSprites[i]
		if psp.State == nil {
			continue
		}
		r.drawPSprite(p, psp, lights, mc)
	}
}

func (r *Renderer) drawPSprite(p *game.Player, psp *game.PSprite, lights *[maxLightScale][]byte, mc *maskedClip) {
	fr := r.spriteFrame(psp.State.Sprite, psp.State.Frame)
	if fr == nil || fr.Lump[0] < 0 {
		return
	}
	patch := r.gfx.SpritePatches[fr.Lump[0]]
	flip := fr.Flip[0]
	tx := psp.SX - Int(160)
	tx -= Int(patch.LeftOff)
	x1 := int((r.centerXFrac + Mul(tx, r.pspriteScale)) >> FracBits)
	if x1 > r.viewWidth {
		return
	}
	tx += Int(patch.Width)
	x2 := int((r.centerXFrac+Mul(tx, r.pspriteScale))>>FracBits) - 1
	if x2 < 0 {
		return
	}
	vis := visSprite{
		texMid: Int(100) + One/2 - (psp.SY - Int(patch.TopOff)),
		x1:     max(x1, 0),
		x2:     min(x2, r.viewWidth-1),
		scale:  r.pspriteScale,
		patch:  patch,
	}
	if flip {
		vis.xiscale = -r.pspriteIScale
		vis.startFrac = Int(patch.Width) - 1
	} else {
		vis.xiscale = r.pspriteIScale
	}
	if vis.x1 > x1 {
		vis.startFrac += vis.xiscale * Fixed(vis.x1-x1)
	}
	inv := p.Powers[game.PwInvisibility]
	switch {
	case inv > 4*32 || inv&8 != 0:
		vis.colormap = nil
	case r.fixedColormap != nil:
		vis.colormap = r.fixedColormap
	case psp.State.Frame&game.FFFullBright != 0:
		vis.colormap = r.colormaps[0]
	default:
		vis.colormap = lights[maxLightScale-1]
	}
	r.drawVisSprite(&vis, mc)
}

// Project maps a point to the screen of the last RenderView. scale is
// pixels per map unit.
func (r *Renderer) Project(x, y, z Fixed) (sx, sy int, scale Fixed, ok bool) {
	trx, try := x-r.viewX_, y-r.viewY_
	tz := Mul(trx, r.viewCos) + Mul(try, r.viewSin)
	if tz < minZ {
		return 0, 0, 0, false
	}
	scale = Div(r.projection, tz)
	tx := Mul(trx, r.viewSin) - Mul(try, r.viewCos)
	if Abs(tx) > tz<<2 {
		return 0, 0, 0, false
	}
	sx = int((r.centerXFrac + Mul(tx, scale)) >> FracBits)
	sy = int((r.centerYFrac - Mul(z-r.viewZ, scale)) >> FracBits)
	return sx, sy, scale, true
}
