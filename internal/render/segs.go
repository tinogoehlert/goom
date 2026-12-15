package render

import (
	. "github.com/tinogoehlert/goom/internal/fixed"
	"github.com/tinogoehlert/goom/internal/game"
)

const (
	silNone   = 0
	silBottom = 1
	silTop    = 2
	silBoth   = 3

	heightBits = 12
	heightUnit = 1 << heightBits

	maskDone = int32(-0x80000000)
)

// drawSeg is a drawn wall, kept for sprite clipping and masked textures.
type drawSeg struct {
	curline                   *game.Seg
	x1, x2                    int
	scale1, scale2, scaleStep Fixed
	silhouette                int
	bsilHeight, tsilHeight    Fixed
	// clip arrays indexed by x-x1, nil if not set
	sprTopClip, sprBottomClip []int16
	maskedCols                []int32
}

type segState struct {
	curline     *game.Seg
	frontSector *game.Sector
	backSector  *game.Sector
	angle1      Angle
	normalAngle Angle
	distance    Fixed
	offset      Fixed
	centerAngle Angle

	x, stopX                           int
	scale, scaleStep                   Fixed
	segTextured                        bool
	markFloor, markCeil                bool
	maskedTexture                      bool
	midTex, topTex, bottomTex          int
	midTexMid, topTexMid, bottomTexMid Fixed
	topFrac, topStep                   Fixed
	bottomFrac, bottomStep             Fixed
	pixHigh, pixHighStep               Fixed
	pixLow, pixLowStep                 Fixed
	wallLights                         *[maxLightScale][]byte
	maskedCols                         []int32
}

func (r *Renderer) allocOpenings(n int) []int16 {
	if r.lastOpening+n > len(r.openings) {
		return make([]int16, n)
	}
	s := r.openings[r.lastOpening : r.lastOpening+n : r.lastOpening+n]
	r.lastOpening += n
	return s
}

func (r *Renderer) storeWallRange(start, stop int) {
	if start > stop || start >= r.viewWidth || stop < 0 {
		return
	}
	s := &r.seg
	seg := s.curline
	side := seg.Side
	line := seg.Line
	front := seg.FrontSector
	back := seg.BackSector
	s.backSector = back
	line.Flags |= game.MLMapped

	s.normalAngle = seg.Angle + Ang90
	offsetAngle := s.normalAngle - s.angle1
	if offsetAngle > Ang180 {
		offsetAngle = -offsetAngle
	}
	if offsetAngle > Ang90 {
		offsetAngle = Ang90
	}
	distAngle := Ang90 - offsetAngle
	hyp := r.pointToDist(seg.V1.X, seg.V1.Y)
	s.distance = Mul(hyp, Sin(distAngle))

	ds := drawSeg{curline: seg, x1: start, x2: stop}
	s.x = start
	s.stopX = stop + 1
	ds.scale1 = r.scaleFromGlobalAngle(r.viewAngle + r.xToViewAngle[start])
	s.scale = ds.scale1
	if stop > start {
		ds.scale2 = r.scaleFromGlobalAngle(r.viewAngle + r.xToViewAngle[stop])
		ds.scaleStep = (ds.scale2 - s.scale) / Fixed(stop-start)
	} else {
		ds.scale2 = ds.scale1
	}
	s.scaleStep = ds.scaleStep

	worldTop := front.CeilingHeight - r.viewZ
	worldBottom := front.FloorHeight - r.viewZ
	var worldHigh, worldLow Fixed
	s.midTex, s.topTex, s.bottomTex = 0, 0, 0
	s.maskedTexture = false
	s.maskedCols = nil
	tt := r.gfx.TextureTrans
	texH := func(t int) Fixed { return Int(r.gfx.Textures[t].Height) }

	if back == nil {
		s.midTex = tt[side.MidTexture]
		s.markFloor, s.markCeil = true, true
		if line.Flags&game.MLDontPegBottom != 0 {
			s.midTexMid = front.FloorHeight + texH(side.MidTexture) - r.viewZ
		} else {
			s.midTexMid = worldTop
		}
		s.midTexMid += side.RowOffset
		ds.silhouette = silBoth
		ds.sprTopClip = r.screenHeightArray[start : stop+1]
		ds.sprBottomClip = r.negOneArray[start : stop+1]
		ds.bsilHeight = Max
		ds.tsilHeight = Min
	} else {
		if front.FloorHeight > back.FloorHeight {
			ds.silhouette = silBottom
			ds.bsilHeight = front.FloorHeight
		} else if back.FloorHeight > r.viewZ {
			ds.silhouette = silBottom
			ds.bsilHeight = Max
		}
		if front.CeilingHeight < back.CeilingHeight {
			ds.silhouette |= silTop
			ds.tsilHeight = front.CeilingHeight
		} else if back.CeilingHeight < r.viewZ {
			ds.silhouette |= silTop
			ds.tsilHeight = Min
		}
		if back.CeilingHeight <= front.FloorHeight {
			ds.sprBottomClip = r.negOneArray[start : stop+1]
			ds.bsilHeight = Max
			ds.silhouette |= silBottom
		}
		if back.FloorHeight >= front.CeilingHeight {
			ds.sprTopClip = r.screenHeightArray[start : stop+1]
			ds.tsilHeight = Min
			ds.silhouette |= silTop
		}
		worldHigh = back.CeilingHeight - r.viewZ
		worldLow = back.FloorHeight - r.viewZ

		// allow height changes in outdoor areas
		if front.CeilingPic == r.skyFlat && back.CeilingPic == r.skyFlat {
			worldTop = worldHigh
		}
		s.markFloor = worldLow != worldBottom || back.FloorPic != front.FloorPic || back.LightLevel != front.LightLevel
		s.markCeil = worldHigh != worldTop || back.CeilingPic != front.CeilingPic || back.LightLevel != front.LightLevel
		if back.CeilingHeight <= front.FloorHeight || back.FloorHeight >= front.CeilingHeight {
			s.markFloor, s.markCeil = true, true // closed door
		}
		if worldHigh < worldTop {
			s.topTex = tt[side.TopTexture]
			if line.Flags&game.MLDontPegTop != 0 {
				s.topTexMid = worldTop
			} else {
				s.topTexMid = back.CeilingHeight + texH(side.TopTexture) - r.viewZ
			}
		}
		if worldLow > worldBottom {
			s.bottomTex = tt[side.BottomTexture]
			if line.Flags&game.MLDontPegBottom != 0 {
				s.bottomTexMid = worldTop
			} else {
				s.bottomTexMid = worldLow
			}
		}
		s.topTexMid += side.RowOffset
		s.bottomTexMid += side.RowOffset
		if side.MidTexture != 0 {
			s.maskedTexture = true
			s.maskedCols = make([]int32, stop-start+1)
			ds.maskedCols = s.maskedCols
		}
	}

	s.segTextured = s.midTex != 0 || s.topTex != 0 || s.bottomTex != 0 || s.maskedTexture
	if s.segTextured {
		offsetAngle := s.normalAngle - s.angle1
		if offsetAngle > Ang180 {
			offsetAngle = -offsetAngle
		}
		if offsetAngle > Ang90 {
			offsetAngle = Ang90
		}
		s.offset = Mul(hyp, Sin(offsetAngle))
		if s.normalAngle-s.angle1 < Ang180 {
			s.offset = -s.offset
		}
		s.offset += side.TextureOffset + seg.Offset
		s.centerAngle = Ang90 + r.viewAngle - s.normalAngle
		light := (front.LightLevel >> lightSegShift) + r.extraLight
		if seg.V1.Y == seg.V2.Y {
			light--
		} else if seg.V1.X == seg.V2.X {
			light++
		}
		light = max(0, min(light, lightLevels-1))
		s.wallLights = &r.scaleLight[light]
	}

	if front.FloorHeight >= r.viewZ {
		s.markFloor = false
	}
	if front.CeilingHeight <= r.viewZ && front.CeilingPic != r.skyFlat {
		s.markCeil = false
	}

	worldTop >>= 4
	worldBottom >>= 4
	s.topStep = -Mul(s.scaleStep, worldTop)
	s.topFrac = (r.centerYFrac >> 4) - Mul(worldTop, s.scale)
	s.bottomStep = -Mul(s.scaleStep, worldBottom)
	s.bottomFrac = (r.centerYFrac >> 4) - Mul(worldBottom, s.scale)
	if back != nil {
		worldHigh >>= 4
		worldLow >>= 4
		if worldHigh < worldTop {
			s.pixHigh = (r.centerYFrac >> 4) - Mul(worldHigh, s.scale)
			s.pixHighStep = -Mul(s.scaleStep, worldHigh)
		}
		if worldLow > worldBottom {
			s.pixLow = (r.centerYFrac >> 4) - Mul(worldLow, s.scale)
			s.pixLowStep = -Mul(s.scaleStep, worldLow)
		}
	}

	if s.markCeil && r.ceilingPlane != nil {
		r.ceilingPlane = r.checkPlane(r.ceilingPlane, s.x, s.stopX-1)
	} else {
		s.markCeil = false
	}
	if s.markFloor && r.floorPlane != nil {
		r.floorPlane = r.checkPlane(r.floorPlane, s.x, s.stopX-1)
	} else {
		s.markFloor = false
	}

	r.renderSegLoop()

	if (ds.silhouette&silTop != 0 || s.maskedTexture) && ds.sprTopClip == nil {
		ds.sprTopClip = r.allocOpenings(stop - start + 1)
		copy(ds.sprTopClip, r.ceilingClip[start:stop+1])
	}
	if (ds.silhouette&silBottom != 0 || s.maskedTexture) && ds.sprBottomClip == nil {
		ds.sprBottomClip = r.allocOpenings(stop - start + 1)
		copy(ds.sprBottomClip, r.floorClip[start:stop+1])
	}
	if s.maskedTexture && ds.silhouette&silTop == 0 {
		ds.silhouette |= silTop
		ds.tsilHeight = Min
	}
	if s.maskedTexture && ds.silhouette&silBottom == 0 {
		ds.silhouette |= silBottom
		ds.bsilHeight = Max
	}
	r.drawSegs = append(r.drawSegs, ds)
}

func (r *Renderer) renderSegLoop() {
	s := &r.seg
	var textureColumn int
	var colormap []byte
	var iscale Fixed
	start := s.x
	for ; s.x < s.stopX; s.x++ {
		x := s.x
		yl := int((s.topFrac + heightUnit - 1) >> heightBits)
		if yl < int(r.ceilingClip[x])+1 {
			yl = int(r.ceilingClip[x]) + 1
		}
		if s.markCeil {
			top := int(r.ceilingClip[x]) + 1
			bottom := yl - 1
			if bottom >= int(r.floorClip[x]) {
				bottom = int(r.floorClip[x]) - 1
			}
			if top <= bottom {
				r.ceilingPlane.top[x+1] = uint16(top)
				r.ceilingPlane.bottom[x+1] = uint16(bottom)
			}
		}
		yh := int(s.bottomFrac >> heightBits)
		if yh >= int(r.floorClip[x]) {
			yh = int(r.floorClip[x]) - 1
		}
		if s.markFloor {
			top := yh + 1
			bottom := int(r.floorClip[x]) - 1
			if top <= int(r.ceilingClip[x]) {
				top = int(r.ceilingClip[x]) + 1
			}
			if top <= bottom {
				r.floorPlane.top[x+1] = uint16(top)
				r.floorPlane.bottom[x+1] = uint16(bottom)
			}
		}
		if s.segTextured {
			// the table covers 180°; grazing angles run past it
			angle := ((s.centerAngle + r.xToViewAngle[x]) >> AngleToFine) & (FineAngles/2 - 1)
			textureColumn = int((s.offset - Mul(FineTangent[angle], s.distance)) >> FracBits)
			idx := int(s.scale >> lightScaleShift)
			if idx >= maxLightScale {
				idx = maxLightScale - 1
			}
			if r.fixedColormap != nil {
				colormap = r.fixedColormap
			} else {
				colormap = s.wallLights[idx]
			}
			iscale = Fixed(uint32(0xffffffff) / uint32(s.scale))
		}
		if s.midTex != 0 {
			tex := r.gfx.Textures[s.midTex]
			r.drawColumn(x, yl, yh, iscale, s.midTexMid, tex.Column(textureColumn), colormap)
			r.ceilingClip[x] = int16(r.viewHeight)
			r.floorClip[x] = -1
		} else {
			if s.topTex != 0 {
				mid := int(s.pixHigh >> heightBits)
				s.pixHigh += s.pixHighStep
				if mid >= int(r.floorClip[x]) {
					mid = int(r.floorClip[x]) - 1
				}
				if mid >= yl {
					tex := r.gfx.Textures[s.topTex]
					r.drawColumn(x, yl, mid, iscale, s.topTexMid, tex.Column(textureColumn), colormap)
					r.ceilingClip[x] = int16(mid)
				} else {
					r.ceilingClip[x] = int16(yl - 1)
				}
			} else if s.markCeil {
				r.ceilingClip[x] = int16(yl - 1)
			}
			if s.bottomTex != 0 {
				mid := int((s.pixLow + heightUnit - 1) >> heightBits)
				s.pixLow += s.pixLowStep
				if mid <= int(r.ceilingClip[x]) {
					mid = int(r.ceilingClip[x]) + 1
				}
				if mid <= yh {
					tex := r.gfx.Textures[s.bottomTex]
					r.drawColumn(x, mid, yh, iscale, s.bottomTexMid, tex.Column(textureColumn), colormap)
					r.floorClip[x] = int16(mid)
				} else {
					r.floorClip[x] = int16(yh + 1)
				}
			} else if s.markFloor {
				r.floorClip[x] = int16(yh + 1)
			}
			if s.maskedTexture {
				s.maskedCols[x-start] = int32(textureColumn)
			}
		}
		s.scale += s.scaleStep
		s.topFrac += s.topStep
		s.bottomFrac += s.bottomStep
	}
}

func (r *Renderer) renderMaskedSegRange(ds *drawSeg, x1, x2 int) {
	seg := ds.curline
	front := seg.FrontSector
	back := seg.BackSector
	if back == nil {
		return
	}
	texnum := r.gfx.TextureTrans[seg.Side.MidTexture]
	tex := r.gfx.Textures[texnum]
	light := (front.LightLevel >> lightSegShift) + r.extraLight
	if seg.V1.Y == seg.V2.Y {
		light--
	} else if seg.V1.X == seg.V2.X {
		light++
	}
	light = max(0, min(light, lightLevels-1))
	lights := &r.scaleLight[light]

	scale := ds.scale1 + Fixed(x1-ds.x1)*ds.scaleStep
	var texMid Fixed
	if seg.Line.Flags&game.MLDontPegBottom != 0 {
		texMid = max(front.FloorHeight, back.FloorHeight) + Int(tex.Height) - r.viewZ
	} else {
		texMid = min(front.CeilingHeight, back.CeilingHeight) - r.viewZ
	}
	texMid += seg.Side.RowOffset

	mc := maskedClip{top: ds.sprTopClip, bottom: ds.sprBottomClip, base: ds.x1}
	for x := x1; x <= x2; x++ {
		col := ds.maskedCols[x-ds.x1]
		if col != maskDone {
			colormap := r.fixedColormap
			if colormap == nil {
				idx := min(int(scale>>lightScaleShift), maxLightScale-1)
				colormap = lights[idx]
			}
			topScreen := r.centerYFrac - Mul(texMid, scale)
			iscale := Fixed(uint32(0xffffffff) / uint32(scale))
			r.drawMaskedColumn(x, tex.MaskedColumn(int(col)), topScreen, scale, iscale, texMid, colormap, &mc)
			ds.maskedCols[x-ds.x1] = maskDone
		}
		scale += ds.scaleStep
	}
}

func pointOnSegSide(x, y Fixed, seg *game.Seg) bool {
	lx, ly := seg.V1.X, seg.V1.Y
	ldx, ldy := seg.V2.X-lx, seg.V2.Y-ly
	if ldx == 0 {
		if x <= lx {
			return ldy > 0
		}
		return ldy < 0
	}
	if ldy == 0 {
		if y <= ly {
			return ldx < 0
		}
		return ldx > 0
	}
	dx, dy := x-lx, y-ly
	if (ldy ^ ldx ^ dx ^ dy) < 0 {
		return (ldy ^ dx) < 0
	}
	left := Mul(ldy>>FracBits, dx)
	right := Mul(dy, ldx>>FracBits)
	return right >= left
}
