// Package gfx decodes palettes, colormaps, patches, textures, flats and sprites.
package gfx

import (
	"encoding/binary"
	"fmt"
	"strings"

	"github.com/tinogoehlert/goom/internal/wad"
)

type Palette [256][3]byte

// Post is a run of opaque pixels in a column.
type Post struct {
	Top    int
	Pixels []byte
}

type Patch struct {
	Width, Height   int
	LeftOff, TopOff int
	Columns         [][]Post
}

func ParsePatch(b []byte) (*Patch, error) {
	if len(b) < 8 {
		return nil, fmt.Errorf("patch too small")
	}
	p := &Patch{
		Width:   int(int16(binary.LittleEndian.Uint16(b))),
		Height:  int(int16(binary.LittleEndian.Uint16(b[2:]))),
		LeftOff: int(int16(binary.LittleEndian.Uint16(b[4:]))),
		TopOff:  int(int16(binary.LittleEndian.Uint16(b[6:]))),
	}
	if p.Width <= 0 || p.Width > 4096 || p.Height < 0 || len(b) < 8+p.Width*4 {
		return nil, fmt.Errorf("invalid patch header")
	}
	p.Columns = make([][]Post, p.Width)
	for x := 0; x < p.Width; x++ {
		off := int(binary.LittleEndian.Uint32(b[8+x*4:]))
		top := -1
		for off < len(b) && b[off] != 0xff {
			if off+2 >= len(b) {
				return nil, fmt.Errorf("truncated column")
			}
			t := int(b[off])
			// tall patches: a smaller top delta is relative
			if t <= top {
				t += top
			}
			top = t
			n := int(b[off+1])
			if off+3+n > len(b) {
				return nil, fmt.Errorf("truncated post")
			}
			p.Columns[x] = append(p.Columns[x], Post{Top: t, Pixels: b[off+3 : off+3+n]})
			off += n + 4
		}
	}
	return p, nil
}

// Texture is a composite wall texture, column major.
type Texture struct {
	Name          string
	Width, Height int
	Pixels        []byte   // column major, Width*Height
	Posts         [][]Post // opaque runs per column, used for masked mid textures
}

// Column wraps x.
func (t *Texture) Column(x int) []byte {
	x %= t.Width
	if x < 0 {
		x += t.Width
	}
	return t.Pixels[x*t.Height : (x+1)*t.Height]
}

// MaskedColumn wraps x.
func (t *Texture) MaskedColumn(x int) []Post {
	x %= t.Width
	if x < 0 {
		x += t.Width
	}
	return t.Posts[x]
}

type SpriteFrame struct {
	Rotate bool
	Lump   [8]int // index into Data.SpritePatches
	Flip   [8]bool
}

type Data struct {
	Palettes  []Palette
	Colormaps [][256]byte

	Textures     []*Texture
	TextureNum   map[string]int
	TextureTrans []int // animation translation
	Flats        [][]byte
	FlatNum      map[string]int
	FlatTrans    []int
	SkyFlat      int

	SpritePatches []*Patch
	Sprites       map[string][]SpriteFrame

	arch    *wad.Archive
	patches map[string]*Patch
}

func Load(a *wad.Archive) (*Data, error) {
	d := &Data{arch: a, patches: map[string]*Patch{}}
	pal, err := a.MustLump("PLAYPAL")
	if err != nil {
		return nil, err
	}
	for i := 0; i+768 <= len(pal); i += 768 {
		var p Palette
		for c := range 256 {
			copy(p[c][:], pal[i+c*3:i+c*3+3])
		}
		d.Palettes = append(d.Palettes, p)
	}
	cm, err := a.MustLump("COLORMAP")
	if err != nil {
		return nil, err
	}
	for i := 0; i+256 <= len(cm); i += 256 {
		var m [256]byte
		copy(m[:], cm[i:])
		d.Colormaps = append(d.Colormaps, m)
	}
	if err := d.loadTextures(); err != nil {
		return nil, err
	}
	d.loadFlats()
	d.loadSprites()
	return d, nil
}

// Patch returns nil if the patch is missing.
func (d *Data) Patch(name string) *Patch {
	name = strings.ToUpper(name)
	if p, ok := d.patches[name]; ok {
		return p
	}
	b := d.arch.Lump(name)
	if b == nil {
		d.patches[name] = nil
		return nil
	}
	p, err := ParsePatch(b)
	if err != nil {
		p = nil
	}
	d.patches[name] = p
	return p
}

// loadTextures uses the texture lists of the last WAD that has them, in
// their order, and adds what earlier WADs define beyond that. This lets
// PWADs with their own lists, such as SIGIL and SIGIL II, load together.
func (d *Data) loadTextures() error {
	d.TextureNum = map[string]int{}
	lists := d.textureLists()
	for k := len(lists) - 1; k >= 0; k-- {
		l := lists[k]
		for _, b := range l.textures {
			d.addTextures(b, l.pnames, l.file)
		}
	}
	if len(d.Textures) == 0 {
		return fmt.Errorf("no textures found")
	}
	d.TextureTrans = make([]int, len(d.Textures))
	for i := range d.TextureTrans {
		d.TextureTrans[i] = i
	}
	return nil
}

type textureList struct {
	file     int
	pnames   []string
	textures [][]byte // TEXTURE1, TEXTURE2
}

// textureLists returns one entry per WAD with texture lumps, in load order.
func (d *Data) textureLists() []textureList {
	var lists []textureList
	for _, l := range d.arch.Lumps {
		if l.Name != "TEXTURE1" && l.Name != "TEXTURE2" {
			continue
		}
		if len(lists) == 0 || lists[len(lists)-1].file != l.File {
			lists = append(lists, textureList{file: l.File})
		}
		lists[len(lists)-1].textures = append(lists[len(lists)-1].textures, l.Data)
	}
	for i := range lists {
		if pi := d.arch.IndexUpTo("PNAMES", lists[i].file); pi >= 0 {
			pn := d.arch.Lumps[pi].Data
			n := int(binary.LittleEndian.Uint32(pn))
			for k := range n {
				lists[i].pnames = append(lists[i].pnames, wad.Name8(pn[4+k*8:]))
			}
		}
	}
	return lists
}

func (d *Data) addTextures(b []byte, pnames []string, file int) {
	count := int(binary.LittleEndian.Uint32(b))
	for i := range count {
		off := int(binary.LittleEndian.Uint32(b[4+i*4:]))
		t := b[off:]
		name := wad.Name8(t)
		if _, ok := d.TextureNum[name]; ok {
			continue // a later WAD defines it
		}
		tex := &Texture{
			Name:   name,
			Width:  int(binary.LittleEndian.Uint16(t[12:])),
			Height: int(binary.LittleEndian.Uint16(t[14:])),
		}
		np := int(binary.LittleEndian.Uint16(t[20:]))
		tex.Pixels = make([]byte, tex.Width*tex.Height)
		opaque := make([]bool, len(tex.Pixels))
		for j := range np {
			pb := t[22+j*10:]
			ox := int(int16(binary.LittleEndian.Uint16(pb)))
			oy := int(int16(binary.LittleEndian.Uint16(pb[2:])))
			idx := int(binary.LittleEndian.Uint16(pb[4:]))
			if idx >= len(pnames) {
				continue
			}
			p := d.patchUpTo(pnames[idx], file)
			if p == nil {
				continue
			}
			for x := 0; x < p.Width; x++ {
				tx := ox + x
				if tx < 0 || tx >= tex.Width {
					continue
				}
				for _, post := range p.Columns[x] {
					for k, px := range post.Pixels {
						ty := oy + post.Top + k
						if ty < 0 || ty >= tex.Height {
							continue
						}
						tex.Pixels[tx*tex.Height+ty] = px
						opaque[tx*tex.Height+ty] = true
					}
				}
			}
		}
		tex.Posts = make([][]Post, tex.Width)
		for x := 0; x < tex.Width; x++ {
			col := x * tex.Height
			for y := 0; y < tex.Height; {
				if !opaque[col+y] {
					y++
					continue
				}
				start := y
				for y < tex.Height && opaque[col+y] {
					y++
				}
				tex.Posts[x] = append(tex.Posts[x], Post{Top: start, Pixels: tex.Pixels[col+start : col+y]})
			}
		}
		d.TextureNum[tex.Name] = len(d.Textures)
		d.Textures = append(d.Textures, tex)
	}
}

// patchUpTo is the patch as the given WAD file saw it.
func (d *Data) patchUpTo(name string, file int) *Patch {
	i := d.arch.IndexUpTo(name, file)
	if i < 0 {
		return nil
	}
	if i == d.arch.Index(name) {
		return d.Patch(name)
	}
	p, err := ParsePatch(d.arch.Lumps[i].Data)
	if err != nil {
		return nil
	}
	return p
}

// TextureNumFor returns 0 for "-" and -1 if unknown.
func (d *Data) TextureNumFor(name string) int {
	name = strings.ToUpper(name)
	if name == "" || name[0] == '-' {
		return 0
	}
	if i, ok := d.TextureNum[name]; ok {
		return i
	}
	return -1
}

func (d *Data) loadFlats() {
	d.FlatNum = map[string]int{}
	for _, l := range d.arch.Between("F") {
		if len(l.Data) < 4096 {
			continue
		}
		if i, ok := d.FlatNum[l.Name]; ok { // PWAD override
			d.Flats[i] = l.Data[:4096]
			continue
		}
		d.FlatNum[l.Name] = len(d.Flats)
		d.Flats = append(d.Flats, l.Data[:4096])
	}
	d.FlatTrans = make([]int, len(d.Flats))
	for i := range d.FlatTrans {
		d.FlatTrans[i] = i
	}
	d.SkyFlat = d.FlatNumFor("F_SKY1")
}

func (d *Data) FlatNumFor(name string) int {
	if i, ok := d.FlatNum[strings.ToUpper(name)]; ok {
		return i
	}
	return -1
}

func (d *Data) loadSprites() {
	d.Sprites = map[string][]SpriteFrame{}
	for _, l := range d.arch.Between("S") {
		if len(l.Name) < 6 {
			continue
		}
		p, err := ParsePatch(l.Data)
		if err != nil {
			continue
		}
		idx := len(d.SpritePatches)
		d.SpritePatches = append(d.SpritePatches, p)
		name := l.Name[:4]
		d.addSpriteFrame(name, l.Name[4], l.Name[5], idx, false)
		if len(l.Name) >= 8 {
			d.addSpriteFrame(name, l.Name[6], l.Name[7], idx, true)
		}
	}
}

func (d *Data) addSpriteFrame(name string, frame, rot byte, lump int, flip bool) {
	f := int(frame - 'A')
	if f < 0 || f > 28 {
		return
	}
	frames := d.Sprites[name]
	for len(frames) <= f {
		frames = append(frames, SpriteFrame{Lump: [8]int{-1, -1, -1, -1, -1, -1, -1, -1}})
	}
	fr := &frames[f]
	if rot == '0' {
		fr.Rotate = false
		for i := range 8 {
			fr.Lump[i] = lump
			fr.Flip[i] = flip
		}
	} else if r := int(rot - '1'); r >= 0 && r < 8 {
		fr.Rotate = true
		fr.Lump[r] = lump
		fr.Flip[r] = flip
	}
	d.Sprites[name] = frames
}
