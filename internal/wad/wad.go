// Package wad reads WAD files into one lump directory; later files override.
package wad

import (
	"encoding/binary"
	"errors"
	"fmt"
	"os"
	"strings"
)

type Lump struct {
	Name string
	Data []byte
	File int // index of the WAD in load order
}

type Archive struct {
	Lumps []Lump
	index map[string]int // last occurrence wins
}

func Open(files ...string) (*Archive, error) {
	a := &Archive{index: map[string]int{}}
	for i, f := range files {
		if err := a.add(f, i); err != nil {
			return nil, err
		}
	}
	return a, nil
}

func (a *Archive) add(file string, fileIdx int) error {
	data, err := os.ReadFile(file)
	if err != nil {
		return err
	}
	if len(data) < 12 {
		return fmt.Errorf("%s: too small for a WAD", file)
	}
	kind := string(data[:4])
	if kind != "IWAD" && kind != "PWAD" {
		return fmt.Errorf("%s: not a WAD (%q)", file, kind)
	}
	n := int(binary.LittleEndian.Uint32(data[4:]))
	dir := int(binary.LittleEndian.Uint32(data[8:]))
	if dir+n*16 > len(data) {
		return fmt.Errorf("%s: directory out of range", file)
	}
	for i := range n {
		e := data[dir+i*16:]
		pos := int(binary.LittleEndian.Uint32(e))
		size := int(binary.LittleEndian.Uint32(e[4:]))
		if pos+size > len(data) {
			return fmt.Errorf("%s: lump %d out of range", file, i)
		}
		l := Lump{Name: name8(e[8:16]), Data: data[pos : pos+size], File: fileIdx}
		a.index[l.Name] = len(a.Lumps)
		a.Lumps = append(a.Lumps, l)
	}
	return nil
}

func name8(b []byte) string {
	if i := indexByte(b[:8], 0); i >= 0 {
		b = b[:i]
	} else {
		b = b[:8]
	}
	return strings.ToUpper(string(b))
}

// Name8 converts an 8 byte NUL padded name to upper case.
func Name8(b []byte) string { return name8(b) }

func indexByte(b []byte, c byte) int {
	for i, v := range b {
		if v == c {
			return i
		}
	}
	return -1
}

// IndexUpTo returns the last lump with the name loaded no later than the
// given file, as that file saw it, or -1.
func (a *Archive) IndexUpTo(name string, file int) int {
	name = strings.ToUpper(name)
	for i := len(a.Lumps) - 1; i >= 0; i-- {
		if l := &a.Lumps[i]; l.File <= file && l.Name == name {
			return i
		}
	}
	return -1
}

// Index returns the last lump with the name, or -1.
func (a *Archive) Index(name string) int {
	if i, ok := a.index[strings.ToUpper(name)]; ok {
		return i
	}
	return -1
}

func (a *Archive) Has(name string) bool { return a.Index(name) >= 0 }

func (a *Archive) Lump(name string) []byte {
	if i := a.Index(name); i >= 0 {
		return a.Lumps[i].Data
	}
	return nil
}

var ErrNotFound = errors.New("lump not found")

func (a *Archive) MustLump(name string) ([]byte, error) {
	if i := a.Index(name); i >= 0 {
		return a.Lumps[i].Data, nil
	}
	return nil, fmt.Errorf("%w: %s", ErrNotFound, name)
}

// Between returns the lumps between markers like S_START/S_END (or SS_START).
func (a *Archive) Between(prefix string) []Lump {
	var out []Lump
	in := false
	for _, l := range a.Lumps {
		switch l.Name {
		case prefix + "_START", prefix + prefix + "_START":
			in = true
			continue
		case prefix + "_END", prefix + prefix + "_END":
			in = false
			continue
		}
		if in && len(l.Data) > 0 {
			out = append(out, l)
		}
	}
	return out
}
