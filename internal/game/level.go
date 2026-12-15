package game

import (
	"encoding/binary"
	"fmt"

	. "github.com/tinogoehlert/goom/internal/fixed"
	"github.com/tinogoehlert/goom/internal/gfx"
	"github.com/tinogoehlert/goom/internal/wad"
)

// Bounding box indices.
const (
	BoxTop = iota
	BoxBottom
	BoxLeft
	BoxRight
)

// Line flags.
const (
	MLBlocking      = 1
	MLBlockMonsters = 2
	MLTwoSided      = 4
	MLDontPegTop    = 8
	MLDontPegBottom = 16
	MLSecret        = 32
	MLSoundBlock    = 64
	MLDontDraw      = 128
	MLMapped        = 256
)

// Slope types of lines.
const (
	stHorizontal = iota
	stVertical
	stPositive
	stNegative
)

// Vertex is a map vertex.
type Vertex struct{ X, Y Fixed }

// Sector is a map sector with its runtime state.
type Sector struct {
	ID                         int
	FloorHeight, CeilingHeight Fixed
	FloorPic, CeilingPic       int
	LightLevel                 int
	Special, Tag               int
	SoundTraversed             int
	SoundTarget                *Mobj
	BlockBox                   [4]int
	SoundOrg                   Mobj // only X/Y used as sound origin
	ValidCount                 int
	RenderValid                int // used by the renderer only
	ThingList                  *Mobj
	SpecialData                thinker
	interp                     sectorInterp
	Lines                      []*Line
}

// Side is one side of a line.
type Side struct {
	TextureOffset, RowOffset              Fixed
	TopTexture, BottomTexture, MidTexture int
	Sector                                *Sector
}

// Line is a map linedef.
type Line struct {
	ID                      int
	V1, V2                  *Vertex
	Dx, Dy                  Fixed
	Flags                   int
	Special, Tag            int
	SideNum                 [2]int
	BBox                    [4]Fixed
	SlopeType               int
	FrontSector, BackSector *Sector
	ValidCount              int
	SpecialData             thinker
}

// Seg is a part of a line bordering a subsector.
type Seg struct {
	V1, V2                  *Vertex
	Offset                  Fixed
	Angle                   Angle
	Side                    *Side
	Line                    *Line
	FrontSector, BackSector *Sector
}

// Subsector is a convex leaf of the BSP tree.
type Subsector struct {
	Sector    *Sector
	NumLines  int
	FirstLine int
}

// Node is a BSP partition.
type Node struct {
	X, Y, Dx, Dy Fixed
	BBox         [2][4]Fixed
	Children     [2]uint16
}

// NFSubsector flags a node child as subsector.
const NFSubsector = 0x8000

// MapThing is a spawn spot from the THINGS lump.
type MapThing struct {
	X, Y, Angle, Type, Options int16
}

// Level holds the geometry of the current map.
type Level struct {
	Name       string
	Vertexes   []Vertex
	Sectors    []Sector
	Sides      []Side
	Lines      []Line
	Segs       []Seg
	Subsectors []Subsector
	Nodes      []Node
	Things     []MapThing

	BmapOrgX, BmapOrgY    Fixed
	BmapWidth, BmapHeight int
	Blockmap              [][]int32 // line lists per block
	BlockLinks            []*Mobj
	Reject                []byte
}

func i16(b []byte) int { return int(int16(binary.LittleEndian.Uint16(b))) }
func u16(b []byte) int { return int(binary.LittleEndian.Uint16(b)) }

func LoadLevel(a *wad.Archive, g *gfx.Data, name string) (*Level, error) {
	base := a.Index(name)
	if base < 0 {
		return nil, fmt.Errorf("map %s not found", name)
	}
	lump := func(off int, want string) []byte {
		if base+off < len(a.Lumps) && a.Lumps[base+off].Name == want {
			return a.Lumps[base+off].Data
		}
		return nil
	}
	l := &Level{Name: name}
	names := []string{"THINGS", "LINEDEFS", "SIDEDEFS", "VERTEXES", "SEGS", "SSECTORS", "NODES", "SECTORS", "REJECT", "BLOCKMAP"}
	data := map[string][]byte{}
	for i, n := range names {
		data[n] = lump(i+1, n)
		if data[n] == nil && n != "REJECT" && n != "BLOCKMAP" {
			return nil, fmt.Errorf("map %s: missing lump %s", name, n)
		}
	}

	l.loadVertexes(data["VERTEXES"])
	l.loadSectors(data["SECTORS"], g)
	l.loadSides(data["SIDEDEFS"], g)
	l.loadLines(data["LINEDEFS"])
	l.loadSegs(data["SEGS"])
	l.loadSubsectors(data["SSECTORS"])
	l.loadNodes(data["NODES"])
	l.loadThings(data["THINGS"])
	l.Reject = data["REJECT"]
	if err := l.loadBlockmap(data["BLOCKMAP"]); err != nil {
		return nil, err
	}
	l.groupLines()
	return l, nil
}

func (l *Level) loadVertexes(b []byte) {
	l.Vertexes = make([]Vertex, len(b)/4)
	for i := range l.Vertexes {
		l.Vertexes[i] = Vertex{Int(i16(b[i*4:])), Int(i16(b[i*4+2:]))}
	}
}

func (l *Level) loadSectors(b []byte, g *gfx.Data) {
	l.Sectors = make([]Sector, len(b)/26)
	for i := range l.Sectors {
		r := b[i*26:]
		s := &l.Sectors[i]
		s.ID = i
		s.FloorHeight = Int(i16(r))
		s.CeilingHeight = Int(i16(r[2:]))
		s.FloorPic = g.FlatNumFor(wad.Name8(r[4:]))
		s.CeilingPic = g.FlatNumFor(wad.Name8(r[12:]))
		if s.FloorPic < 0 {
			s.FloorPic = 0
		}
		if s.CeilingPic < 0 {
			s.CeilingPic = 0
		}
		s.LightLevel = i16(r[20:])
		s.Special = i16(r[22:])
		s.Tag = i16(r[24:])
	}
}

func (l *Level) loadSides(b []byte, g *gfx.Data) {
	l.Sides = make([]Side, len(b)/30)
	tex := func(n string) int {
		t := g.TextureNumFor(n)
		if t < 0 {
			return 0
		}
		return t
	}
	for i := range l.Sides {
		r := b[i*30:]
		s := &l.Sides[i]
		s.TextureOffset = Int(i16(r))
		s.RowOffset = Int(i16(r[2:]))
		s.TopTexture = tex(wad.Name8(r[4:]))
		s.BottomTexture = tex(wad.Name8(r[12:]))
		s.MidTexture = tex(wad.Name8(r[20:]))
		sec := u16(r[28:])
		if sec >= len(l.Sectors) {
			sec = 0
		}
		s.Sector = &l.Sectors[sec]
	}
}

func (l *Level) loadLines(b []byte) {
	l.Lines = make([]Line, len(b)/14)
	for i := range l.Lines {
		r := b[i*14:]
		ln := &l.Lines[i]
		ln.ID = i
		ln.V1 = &l.Vertexes[u16(r)]
		ln.V2 = &l.Vertexes[u16(r[2:])]
		ln.Flags = u16(r[4:])
		ln.Special = i16(r[6:])
		ln.Tag = i16(r[8:])
		ln.SideNum = [2]int{i16(r[10:]), i16(r[12:])}
		ln.Dx = ln.V2.X - ln.V1.X
		ln.Dy = ln.V2.Y - ln.V1.Y
		switch {
		case ln.Dx == 0:
			ln.SlopeType = stVertical
		case ln.Dy == 0:
			ln.SlopeType = stHorizontal
		case Div(ln.Dy, ln.Dx) > 0:
			ln.SlopeType = stPositive
		default:
			ln.SlopeType = stNegative
		}
		ln.BBox[BoxLeft], ln.BBox[BoxRight] = min(ln.V1.X, ln.V2.X), max(ln.V1.X, ln.V2.X)
		ln.BBox[BoxBottom], ln.BBox[BoxTop] = min(ln.V1.Y, ln.V2.Y), max(ln.V1.Y, ln.V2.Y)
		if ln.SideNum[0] >= 0 && ln.SideNum[0] < len(l.Sides) {
			ln.FrontSector = l.Sides[ln.SideNum[0]].Sector
		} else {
			ln.SideNum[0] = -1
		}
		if ln.SideNum[1] >= 0 && ln.SideNum[1] < len(l.Sides) {
			ln.BackSector = l.Sides[ln.SideNum[1]].Sector
		} else {
			ln.SideNum[1] = -1
		}
	}
}

func (l *Level) loadSegs(b []byte) {
	l.Segs = make([]Seg, len(b)/12)
	for i := range l.Segs {
		r := b[i*12:]
		s := &l.Segs[i]
		s.V1 = &l.Vertexes[u16(r)]
		s.V2 = &l.Vertexes[u16(r[2:])]
		s.Angle = Angle(u16(r[4:]) << 16)
		ln := &l.Lines[u16(r[6:])]
		side := u16(r[8:])
		s.Offset = Int(i16(r[10:]))
		s.Line = ln
		s.Side = &l.Sides[ln.SideNum[side]]
		s.FrontSector = s.Side.Sector
		if ln.Flags&MLTwoSided != 0 && ln.SideNum[side^1] >= 0 {
			s.BackSector = l.Sides[ln.SideNum[side^1]].Sector
		}
	}
}

func (l *Level) loadSubsectors(b []byte) {
	l.Subsectors = make([]Subsector, len(b)/4)
	for i := range l.Subsectors {
		ss := &l.Subsectors[i]
		ss.NumLines = u16(b[i*4:])
		ss.FirstLine = u16(b[i*4+2:])
		ss.Sector = l.Segs[ss.FirstLine].Side.Sector
	}
}

func (l *Level) loadNodes(b []byte) {
	l.Nodes = make([]Node, len(b)/28)
	for i := range l.Nodes {
		r := b[i*28:]
		n := &l.Nodes[i]
		n.X, n.Y = Int(i16(r)), Int(i16(r[2:]))
		n.Dx, n.Dy = Int(i16(r[4:])), Int(i16(r[6:]))
		for c := range 2 {
			for k := range 4 {
				n.BBox[c][k] = Int(i16(r[8+c*8+k*2:]))
			}
			n.Children[c] = uint16(u16(r[24+c*2:]))
		}
	}
}

func (l *Level) loadThings(b []byte) {
	l.Things = make([]MapThing, len(b)/10)
	for i := range l.Things {
		r := b[i*10:]
		l.Things[i] = MapThing{int16(i16(r)), int16(i16(r[2:])), int16(i16(r[4:])), int16(i16(r[6:])), int16(i16(r[8:]))}
	}
}

func (l *Level) loadBlockmap(b []byte) error {
	if len(b) < 8 {
		l.buildBlockmap()
		return nil
	}
	l.BmapOrgX = Int(i16(b))
	l.BmapOrgY = Int(i16(b[2:]))
	l.BmapWidth = u16(b[4:])
	l.BmapHeight = u16(b[6:])
	n := l.BmapWidth * l.BmapHeight
	if len(b) < 8+n*2 {
		l.buildBlockmap()
		return nil
	}
	l.Blockmap = make([][]int32, n)
	for i := range n {
		off := u16(b[8+i*2:]) * 2
		if off+2 > len(b) {
			continue
		}
		off += 2 // skip leading 0
		for off+2 <= len(b) {
			v := u16(b[off:])
			if v == 0xffff {
				break
			}
			if v < len(l.Lines) {
				l.Blockmap[i] = append(l.Blockmap[i], int32(v))
			}
			off += 2
		}
	}
	l.BlockLinks = make([]*Mobj, n)
	return nil
}

// buildBlockmap creates a blockmap for maps that lack one.
func (l *Level) buildBlockmap() {
	minx, miny := Max, Max
	maxx, maxy := Min, Min
	for _, v := range l.Vertexes {
		minx, miny = min(minx, v.X), min(miny, v.Y)
		maxx, maxy = max(maxx, v.X), max(maxy, v.Y)
	}
	l.BmapOrgX, l.BmapOrgY = minx-Int(8), miny-Int(8)
	l.BmapWidth = int((maxx-l.BmapOrgX)>>23) + 1
	l.BmapHeight = int((maxy-l.BmapOrgY)>>23) + 1
	l.Blockmap = make([][]int32, l.BmapWidth*l.BmapHeight)
	for i := range l.Lines {
		ln := &l.Lines[i]
		x0 := int((ln.BBox[BoxLeft] - l.BmapOrgX) >> 23)
		x1 := int((ln.BBox[BoxRight] - l.BmapOrgX) >> 23)
		y0 := int((ln.BBox[BoxBottom] - l.BmapOrgY) >> 23)
		y1 := int((ln.BBox[BoxTop] - l.BmapOrgY) >> 23)
		for y := y0; y <= y1; y++ {
			for x := x0; x <= x1; x++ {
				l.Blockmap[y*l.BmapWidth+x] = append(l.Blockmap[y*l.BmapWidth+x], int32(i))
			}
		}
	}
	l.BlockLinks = make([]*Mobj, len(l.Blockmap))
}

func (l *Level) groupLines() {
	for i := range l.Lines {
		ln := &l.Lines[i]
		if ln.FrontSector != nil {
			ln.FrontSector.Lines = append(ln.FrontSector.Lines, ln)
		}
		if ln.BackSector != nil && ln.BackSector != ln.FrontSector {
			ln.BackSector.Lines = append(ln.BackSector.Lines, ln)
		}
	}
	for i := range l.Sectors {
		s := &l.Sectors[i]
		box := [4]Fixed{Min, Max, Max, Min}
		for _, ln := range s.Lines {
			for _, v := range []*Vertex{ln.V1, ln.V2} {
				box[BoxTop] = max(box[BoxTop], v.Y)
				box[BoxBottom] = min(box[BoxBottom], v.Y)
				box[BoxRight] = max(box[BoxRight], v.X)
				box[BoxLeft] = min(box[BoxLeft], v.X)
			}
		}
		s.SoundOrg.X = (box[BoxRight] + box[BoxLeft]) / 2
		s.SoundOrg.Y = (box[BoxTop] + box[BoxBottom]) / 2
		clamp := func(v, lim int) int { return max(0, min(v, lim-1)) }
		s.BlockBox[BoxTop] = clamp(int((box[BoxTop]-l.BmapOrgY+MaxRadius)>>23), l.BmapHeight)
		s.BlockBox[BoxBottom] = clamp(int((box[BoxBottom]-l.BmapOrgY-MaxRadius)>>23), l.BmapHeight)
		s.BlockBox[BoxRight] = clamp(int((box[BoxRight]-l.BmapOrgX+MaxRadius)>>23), l.BmapWidth)
		s.BlockBox[BoxLeft] = clamp(int((box[BoxLeft]-l.BmapOrgX-MaxRadius)>>23), l.BmapWidth)
	}
}

// PointOnSide returns 0 for front, 1 for back.
func (n *Node) PointOnSide(x, y Fixed) int {
	if n.Dx == 0 {
		if x <= n.X {
			return b2i(n.Dy > 0)
		}
		return b2i(n.Dy < 0)
	}
	if n.Dy == 0 {
		if y <= n.Y {
			return b2i(n.Dx < 0)
		}
		return b2i(n.Dx > 0)
	}
	dx, dy := x-n.X, y-n.Y
	if (n.Dy^n.Dx^dx^dy)&-0x80000000 != 0 {
		return b2i((n.Dy^dx)&-0x80000000 != 0)
	}
	left := Mul(n.Dy>>FracBits, dx)
	right := Mul(dy, n.Dx>>FracBits)
	return b2i(right >= left)
}

func b2i(b bool) int {
	if b {
		return 1
	}
	return 0
}

func (l *Level) PointInSubsector(x, y Fixed) *Subsector {
	if len(l.Nodes) == 0 {
		return &l.Subsectors[0]
	}
	n := len(l.Nodes) - 1
	for n&NFSubsector == 0 {
		node := &l.Nodes[n]
		n = int(node.Children[node.PointOnSide(x, y)])
	}
	return &l.Subsectors[n&^NFSubsector]
}
