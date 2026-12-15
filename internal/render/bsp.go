package render

import (
	. "github.com/tinogoehlert/goom/internal/fixed"
	"github.com/tinogoehlert/goom/internal/game"
)

// clipRange is a range of columns occluded by solid walls.
type clipRange struct{ first, last int }

func (r *Renderer) clearClipSegs() {
	r.solidSegs = append(r.solidSegs[:0],
		clipRange{-0x7fffffff, -1},
		clipRange{r.viewWidth, 0x7fffffff})
}

func (r *Renderer) clipSolidWallSegment(first, last int) {
	i := 0
	for r.solidSegs[i].last < first-1 {
		i++
	}
	start := &r.solidSegs[i]
	if first < start.first {
		if last < start.first-1 {
			// entirely visible: insert a new range
			r.storeWallRange(first, last)
			r.solidSegs = append(r.solidSegs, clipRange{})
			copy(r.solidSegs[i+1:], r.solidSegs[i:])
			r.solidSegs[i] = clipRange{first, last}
			return
		}
		// there is a fragment above start
		r.storeWallRange(first, start.first-1)
		start.first = first
	}
	if last <= start.last {
		return
	}
	next := i
	for last >= r.solidSegs[next+1].first-1 {
		r.storeWallRange(r.solidSegs[next].last+1, r.solidSegs[next+1].first-1)
		next++
		if last <= r.solidSegs[next].last {
			r.solidSegs[i].last = r.solidSegs[next].last
			r.crunch(i, next)
			return
		}
	}
	r.storeWallRange(r.solidSegs[next].last+1, last)
	r.solidSegs[i].last = last
	r.crunch(i, next)
}

// crunch removes the ranges merged into start.
func (r *Renderer) crunch(start, next int) {
	if next == start {
		return
	}
	r.solidSegs = append(r.solidSegs[:start+1], r.solidSegs[next+1:]...)
}

func (r *Renderer) clipPassWallSegment(first, last int) {
	i := 0
	for r.solidSegs[i].last < first-1 {
		i++
	}
	start := r.solidSegs[i]
	if first < start.first {
		if last < start.first-1 {
			r.storeWallRange(first, last)
			return
		}
		r.storeWallRange(first, start.first-1)
	}
	if last <= start.last {
		return
	}
	for last >= r.solidSegs[i+1].first-1 {
		r.storeWallRange(r.solidSegs[i].last+1, r.solidSegs[i+1].first-1)
		i++
		if last <= r.solidSegs[i].last {
			return
		}
	}
	r.storeWallRange(r.solidSegs[i].last+1, last)
}

func (r *Renderer) addLine(seg *game.Seg) {
	r.seg.curline = seg
	angle1 := r.pointToAngle(seg.V1.X, seg.V1.Y)
	angle2 := r.pointToAngle(seg.V2.X, seg.V2.Y)

	span := angle1 - angle2
	if span >= Ang180 {
		return // back side
	}
	r.seg.angle1 = angle1
	angle1 -= r.viewAngle
	angle2 -= r.viewAngle

	tspan := angle1 + r.clipAngle
	if tspan > 2*r.clipAngle {
		tspan -= 2 * r.clipAngle
		if tspan >= span {
			return
		}
		angle1 = r.clipAngle
	}
	tspan = r.clipAngle - angle2
	if tspan > 2*r.clipAngle {
		tspan -= 2 * r.clipAngle
		if tspan >= span {
			return
		}
		angle2 = -r.clipAngle
	}

	angle1 = (angle1 + Ang90) >> AngleToFine
	angle2 = (angle2 + Ang90) >> AngleToFine
	x1 := r.viewAngleToX[angle1]
	x2 := r.viewAngleToX[angle2]
	if x1 == x2 {
		return
	}

	back := seg.BackSector
	if back == nil {
		r.clipSolidWallSegment(x1, x2-1)
		return
	}
	front := seg.FrontSector
	// closed door
	if back.CeilingHeight <= front.FloorHeight || back.FloorHeight >= front.CeilingHeight {
		r.clipSolidWallSegment(x1, x2-1)
		return
	}
	// window
	if back.CeilingHeight != front.CeilingHeight || back.FloorHeight != front.FloorHeight {
		r.clipPassWallSegment(x1, x2-1)
		return
	}
	// same heights on both sides: only draw for a mid texture or other flats/light
	if back.CeilingPic == front.CeilingPic && back.FloorPic == front.FloorPic &&
		back.LightLevel == front.LightLevel && seg.Side.MidTexture == 0 {
		return
	}
	r.clipPassWallSegment(x1, x2-1)
}

var checkCoord = [12][4]int{
	{3, 0, 2, 1}, {3, 0, 2, 0}, {3, 1, 2, 0}, {0},
	{2, 0, 2, 1}, {0, 0, 0, 0}, {3, 1, 3, 0}, {0},
	{2, 0, 3, 1}, {2, 1, 3, 1}, {2, 1, 3, 0},
}

func (r *Renderer) checkBBox(box *[4]Fixed) bool {
	var boxx, boxy int
	switch {
	case r.viewX_ <= box[game.BoxLeft]:
		boxx = 0
	case r.viewX_ < box[game.BoxRight]:
		boxx = 1
	default:
		boxx = 2
	}
	switch {
	case r.viewY_ >= box[game.BoxTop]:
		boxy = 0
	case r.viewY_ > box[game.BoxBottom]:
		boxy = 1
	default:
		boxy = 2
	}
	boxpos := (boxy << 2) + boxx
	if boxpos == 5 {
		return true
	}
	c := checkCoord[boxpos]
	x1, y1, x2, y2 := box[c[0]], box[c[1]], box[c[2]], box[c[3]]

	angle1 := r.pointToAngle(x1, y1) - r.viewAngle
	angle2 := r.pointToAngle(x2, y2) - r.viewAngle
	span := angle1 - angle2
	if span >= Ang180 {
		return true // sitting on a line
	}
	tspan := angle1 + r.clipAngle
	if tspan > 2*r.clipAngle {
		tspan -= 2 * r.clipAngle
		if tspan >= span {
			return false
		}
		angle1 = r.clipAngle
	}
	tspan = r.clipAngle - angle2
	if tspan > 2*r.clipAngle {
		tspan -= 2 * r.clipAngle
		if tspan >= span {
			return false
		}
		angle2 = -r.clipAngle
	}
	angle1 = (angle1 + Ang90) >> AngleToFine
	angle2 = (angle2 + Ang90) >> AngleToFine
	sx1 := r.viewAngleToX[angle1]
	sx2 := r.viewAngleToX[angle2]
	if sx1 == sx2 {
		return false
	}
	sx2--
	i := 0
	for r.solidSegs[i].last < sx2 {
		i++
	}
	if sx1 >= r.solidSegs[i].first && sx2 <= r.solidSegs[i].last {
		return false // clipped
	}
	return true
}

func (r *Renderer) subsector(num int) {
	ss := &r.lvl.Subsectors[num]
	sec := ss.Sector
	r.seg.frontSector = sec

	r.floorPlane = nil
	if sec.FloorHeight < r.viewZ {
		r.floorPlane = r.findPlane(sec.FloorHeight, sec.FloorPic, sec.LightLevel)
	}
	r.ceilingPlane = nil
	if sec.CeilingHeight > r.viewZ || sec.CeilingPic == r.skyFlat {
		r.ceilingPlane = r.findPlane(sec.CeilingHeight, sec.CeilingPic, sec.LightLevel)
	}
	r.addSprites(sec)
	for i := range ss.NumLines {
		r.addLine(&r.lvl.Segs[ss.FirstLine+i])
	}
}

func (r *Renderer) renderBSPNode(bspnum int) {
	for bspnum&game.NFSubsector == 0 {
		node := &r.lvl.Nodes[bspnum]
		side := node.PointOnSide(r.viewX_, r.viewY_)
		r.renderBSPNode(int(node.Children[side]))
		if !r.checkBBox(&node.BBox[side^1]) {
			return
		}
		bspnum = int(node.Children[side^1])
	}
	if bspnum == -1 || bspnum == 0xffff {
		r.subsector(0)
		return
	}
	r.subsector(bspnum &^ game.NFSubsector)
}
