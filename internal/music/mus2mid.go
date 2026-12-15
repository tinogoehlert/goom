// Package music converts Doom MUS lumps into standard MIDI files.
package music

import (
	"bytes"
	"encoding/binary"
	"errors"
)

func IsMIDI(data []byte) bool { return bytes.HasPrefix(data, []byte("MThd")) }

func IsMUS(data []byte) bool { return bytes.HasPrefix(data, []byte("MUS\x1a")) }

// MUS to MIDI controllers; index 0 is program change.
var musControllers = [...]byte{0, 0, 1, 7, 10, 11, 91, 93, 64, 67, 120, 123, 126, 127, 121}

// ToMIDI returns MIDI data unchanged.
func ToMIDI(data []byte) ([]byte, error) {
	if IsMIDI(data) {
		return data, nil
	}
	if !IsMUS(data) || len(data) < 16 {
		return nil, errors.New("music: not a MUS lump")
	}
	scoreLen := int(binary.LittleEndian.Uint16(data[4:]))
	scoreStart := int(binary.LittleEndian.Uint16(data[6:]))
	if scoreStart > len(data) {
		return nil, errors.New("music: bad MUS header")
	}
	score := data[scoreStart:]
	if scoreLen < len(score) {
		score = score[:scoreLen]
	}

	var trk bytes.Buffer
	var delay uint32
	var chanMap [16]int
	for i := range chanMap {
		chanMap[i] = -1
	}
	var velocity [16]byte
	for i := range velocity {
		velocity[i] = 127
	}
	nextChan := 0
	midiChan := func(c int) byte {
		if c == 15 {
			return 9
		}
		if chanMap[c] < 0 {
			if nextChan == 9 {
				nextChan++
			}
			chanMap[c] = nextChan
			nextChan++
		}
		return byte(chanMap[c])
	}
	emit := func(b ...byte) {
		writeVarLen(&trk, delay)
		delay = 0
		trk.Write(b)
	}
	// 500000 µs per quarter at 70 ticks = MUS' 140 Hz
	emit(0xff, 0x51, 3, 0x07, 0xa1, 0x20)

	pos := 0
	next := func() (byte, bool) {
		if pos >= len(score) {
			return 0, false
		}
		b := score[pos]
		pos++
		return b, true
	}
loop:
	for {
		ev, ok := next()
		if !ok {
			break
		}
		c := midiChan(int(ev & 0xf))
		switch (ev >> 4) & 7 {
		case 0: // release note
			n, _ := next()
			emit(0x80|c, n&0x7f, 0)
		case 1: // play note
			n, _ := next()
			if n&0x80 != 0 {
				v, _ := next()
				velocity[ev&0xf] = v & 0x7f
			}
			emit(0x90|c, n&0x7f, velocity[ev&0xf])
		case 2: // pitch bend
			b, _ := next()
			v := uint16(b) << 6
			emit(0xe0|c, byte(v&0x7f), byte(v>>7))
		case 3: // system event
			n, _ := next()
			if int(n) < len(musControllers) && n >= 10 {
				emit(0xb0|c, musControllers[n], 0)
			}
		case 4: // controller
			n, _ := next()
			v, _ := next()
			if v > 127 {
				v = 127
			}
			if n == 0 {
				emit(0xc0|c, v)
			} else if int(n) < len(musControllers) {
				emit(0xb0|c, musControllers[n], v)
			}
		case 5: // end of measure
		case 6: // score end
			break loop
		default:
			return nil, errors.New("music: unknown MUS event")
		}
		if ev&0x80 != 0 {
			var d uint32
			for {
				b, ok := next()
				if !ok {
					break
				}
				d = d<<7 | uint32(b&0x7f)
				if b&0x80 == 0 {
					break
				}
			}
			delay += d
		}
	}
	emit(0xff, 0x2f, 0)

	var out bytes.Buffer
	out.WriteString("MThd")
	binary.Write(&out, binary.BigEndian, []uint32{6})
	binary.Write(&out, binary.BigEndian, []uint16{0, 1, 70})
	out.WriteString("MTrk")
	binary.Write(&out, binary.BigEndian, uint32(trk.Len()))
	out.Write(trk.Bytes())
	return out.Bytes(), nil
}

func writeVarLen(b *bytes.Buffer, v uint32) {
	buf := [5]byte{}
	i := len(buf) - 1
	buf[i] = byte(v & 0x7f)
	for v >>= 7; v > 0; v >>= 7 {
		i--
		buf[i] = byte(v&0x7f) | 0x80
	}
	b.Write(buf[i:])
}
