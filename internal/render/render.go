// Package render is a column/span software renderer for the vanilla BSP.
package render

import (
	. "github.com/tinogoehlert/goom/internal/fixed"
	"github.com/tinogoehlert/goom/internal/game"
	"github.com/tinogoehlert/goom/internal/gfx"
)

// Lighting constants.
const (
	lightLevels     = 16
	lightSegShift   = 4
	maxLightScale   = 48
	lightScaleShift = 12
	maxLightZ       = 128
	lightZShift     = 20
	numColormaps    = 32
	distMap         = 2
	baseWidth       = 320
)

type View struct {
	X, Y, Z       Fixed
	Angle         Angle
	ExtraLight    int
	FixedColormap int // -1 for none
	Player        *game.Player
}

type Renderer struct {
	Width, Height int    // screen size
	Screen        []byte // Width*Height palette indices
	gfx           *gfx.Data
	lvl           *game.Level
	world         *game.World

	// view window
	viewWidth, viewHeight int
	viewX, viewY          int
	centerX, centerY      int
	centerXFrac           Fixed
	centerYFrac           Fixed
	projection            Fixed

	viewAngleToX  [FineAngles / 2]int
	xToViewAngle  []Angle
	clipAngle     Angle
	yslope        []Fixed
	distScale     []Fixed
	scaleLight    [lightLevels][maxLightScale][]byte
	zLight        [lightLevels][maxLightZ][]byte
	colormaps     [][]byte
	pspriteScale  Fixed
	pspriteIScale Fixed

	// per frame view
	viewX_, viewY_, viewZ Fixed
	viewAngle             Angle
	viewSin, viewCos      Fixed
	extraLight            int
	fixedColormap         []byte
	validCount            int

	// sky
	skyTexture int
	skyFlat    int

	// clipping
	solidSegs         []clipRange
	floorClip         []int16
	ceilingClip       []int16
	negOneArray       []int16
	screenHeightArray []int16
	openings          []int16
	lastOpening       int

	drawSegs                 []drawSeg
	visPlanes                []*visPlane
	planePool                []*visPlane
	floorPlane, ceilingPlane *visPlane
	visSprites               []visSprite

	// plane span state
	spanStart              []int
	cachedHeight           []Fixed
	cachedDist             []Fixed
	cachedXStep            []Fixed
	cachedYStep            []Fixed
	planeHeight            Fixed
	planeZLight            [][]byte
	baseXScale, baseYScale Fixed
	basePlaneAngle         Angle

	// segment loop state (see segs.go)
	seg segState

	ylookup   []int
	columnOfs []int

	fuzzPos int

	transPool [][]byte // translated colormaps for player colors
	transUsed int
}

// New takes any width of at least 320*n for a height of 200*n; wider
// screens see more to the sides.
func New(width, height int, g *gfx.Data) *Renderer {
	r := &Renderer{Width: width, Height: height, gfx: g}
	r.Screen = make([]byte, width*height)
	r.colormaps = make([][]byte, len(g.Colormaps))
	for i := range g.Colormaps {
		r.colormaps[i] = g.Colormaps[i][:]
	}
	r.floorClip = make([]int16, width)
	r.ceilingClip = make([]int16, width)
	r.negOneArray = make([]int16, width)
	r.screenHeightArray = make([]int16, width)
	r.openings = make([]int16, width*64)
	r.spanStart = make([]int, height)
	r.cachedHeight = make([]Fixed, height)
	r.cachedDist = make([]Fixed, height)
	r.cachedXStep = make([]Fixed, height)
	r.cachedYStep = make([]Fixed, height)
	r.ylookup = make([]int, height)
	r.columnOfs = make([]int, width)
	r.initLightTables()
	return r
}

func (r *Renderer) Scale() int { return r.Height / 200 }

// SetViewSize takes the status bar height in screen pixels.
func (r *Renderer) SetViewSize(statusBarHeight int) {
	r.viewWidth = r.Width
	r.viewHeight = r.Height - statusBarHeight
	r.viewX = 0
	r.viewY = 0
	r.centerX = r.viewWidth / 2
	r.centerY = r.viewHeight / 2
	r.centerXFrac = Int(r.centerX)
	r.centerYFrac = Int(r.centerY)
	// the focal length of a 4:3 view; wider views only add to the sides
	r.projection = Int(baseWidth * r.Scale() / 2)
	r.pspriteScale = Int(r.Scale())
	r.pspriteIScale = One / Fixed(r.Scale())

	for i := range r.viewHeight {
		r.ylookup[i] = (i + r.viewY) * r.Width
	}
	for i := range r.viewWidth {
		r.columnOfs[i] = r.viewX + i
		r.negOneArray[i] = -1
		r.screenHeightArray[i] = int16(r.viewHeight)
	}
	r.initTextureMapping()

	r.yslope = make([]Fixed, r.viewHeight)
	for i := range r.viewHeight {
		dy := Int(i-r.viewHeight/2) + One/2
		r.yslope[i] = Div(r.projection, Abs(dy))
	}
	r.distScale = make([]Fixed, r.viewWidth)
	for i := range r.viewWidth {
		cosadj := Abs(Cos(r.xToViewAngle[i]))
		r.distScale[i] = Div(One, cosadj)
	}

	// light scale tables depend on the focal length
	for i := range lightLevels {
		startMap := ((lightLevels - 1 - i) * 2) * numColormaps / lightLevels
		for j := range maxLightScale {
			level := startMap - j/r.Scale()/distMap
			level = max(0, min(level, numColormaps-1))
			r.scaleLight[i][j] = r.colormaps[level]
		}
	}
}

func (r *Renderer) initTextureMapping() {
	focal := Div(r.projection, FineTangent[FineAngles/4+FineAngles/8])
	for i := range FineAngles / 2 {
		var t int
		switch {
		case FineTangent[i] > One*2:
			t = -1
		case FineTangent[i] < -One*2:
			t = r.viewWidth + 1
		default:
			t = int((r.centerXFrac - Mul(FineTangent[i], focal) + One - 1) >> FracBits)
			t = max(-1, min(t, r.viewWidth+1))
		}
		r.viewAngleToX[i] = t
	}
	r.xToViewAngle = make([]Angle, r.viewWidth+1)
	for x := 0; x <= r.viewWidth; x++ {
		i := 0
		for r.viewAngleToX[i] > x {
			i++
		}
		r.xToViewAngle[x] = Angle(i<<AngleToFine) - Ang90
	}
	for i := range FineAngles / 2 {
		if r.viewAngleToX[i] == -1 {
			r.viewAngleToX[i] = 0
		} else if r.viewAngleToX[i] == r.viewWidth+1 {
			r.viewAngleToX[i] = r.viewWidth
		}
	}
	r.clipAngle = r.xToViewAngle[0]
}

func (r *Renderer) initLightTables() {
	for i := range lightLevels {
		startMap := ((lightLevels - 1 - i) * 2) * numColormaps / lightLevels
		for j := range maxLightZ {
			scale := Div(Int(baseWidth/2), Fixed((j+1)<<lightZShift))
			scale >>= lightScaleShift
			level := startMap - int(scale)/distMap
			level = max(0, min(level, numColormaps-1))
			r.zLight[i][j] = r.colormaps[level]
		}
	}
}

func (r *Renderer) SetLevel(w *game.World) {
	r.world = w
	r.lvl = w.Level
	r.skyFlat = r.gfx.SkyFlat
	r.skyTexture = max(0, r.gfx.TextureNumFor(w.SkyTexture()))
}

func (r *Renderer) RenderView(v View) {
	r.viewX_, r.viewY_, r.viewZ = v.X, v.Y, v.Z
	r.viewAngle = v.Angle
	r.viewSin = Sin(v.Angle)
	r.viewCos = Cos(v.Angle)
	r.extraLight = v.ExtraLight
	r.fixedColormap = nil
	if v.FixedColormap >= 0 && v.FixedColormap < len(r.colormaps) {
		r.fixedColormap = r.colormaps[v.FixedColormap]
	}
	r.validCount++

	r.clearClipSegs()
	r.drawSegs = r.drawSegs[:0]
	r.clearPlanes()
	r.visSprites = r.visSprites[:0]
	r.transUsed = 0

	if len(r.lvl.Nodes) == 0 {
		r.subsector(0)
	} else {
		r.renderBSPNode(len(r.lvl.Nodes) - 1)
	}
	r.drawPlanes()
	r.drawMasked(v.Player)
}

func (r *Renderer) pointToAngle(x, y Fixed) Angle {
	return PointToAngle(x-r.viewX_, y-r.viewY_)
}

func (r *Renderer) pointToDist(x, y Fixed) Fixed {
	dx := Abs(x - r.viewX_)
	dy := Abs(y - r.viewY_)
	if dy > dx {
		dx, dy = dy, dx
	}
	if dx == 0 {
		return 0
	}
	angle := (TanToAngle[Div(dy, dx)>>DBits] + Ang90) >> AngleToFine
	return Div(dx, FineSine[angle])
}

func (r *Renderer) scaleFromGlobalAngle(visAngle Angle) Fixed {
	anglea := Ang90 + (visAngle - r.viewAngle)
	angleb := Ang90 + (visAngle - r.seg.normalAngle)
	sinea := FineSine[anglea>>AngleToFine]
	sineb := FineSine[angleb>>AngleToFine]
	num := Mul(r.projection, sineb)
	den := Mul(r.seg.distance, sinea)
	var scale Fixed
	if den > Fixed(num>>16) {
		scale = Div(num, den)
		scale = max(256, min(scale, 64*One*Fixed(r.Scale())))
	} else {
		scale = 64 * One * Fixed(r.Scale())
	}
	return scale
}

func (r *Renderer) lightIndex(level int) int {
	l := (level >> lightSegShift) + r.extraLight
	return max(0, min(l, lightLevels-1))
}

func PlayerView(p *game.Player) View {
	cm := p.FixedColormap
	if cm == 0 {
		cm = -1
	}
	return View{X: p.Mo.X, Y: p.Mo.Y, Z: p.ViewZ, Angle: p.Mo.Angle, ExtraLight: p.ExtraLight, FixedColormap: cm, Player: p}
}
