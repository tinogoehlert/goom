package platform

import (
	"bytes"
	"encoding/binary"
	"fmt"

	"github.com/veandco/go-sdl2/mix"
	"github.com/veandco/go-sdl2/sdl"
)

func (p *Platform) HasAudio() bool { return p.audio }

// LoadSound registers a DMX sound lump.
func (p *Platform) LoadSound(name string, lump []byte) error {
	if !p.audio {
		return nil
	}
	if len(lump) < 8 || binary.LittleEndian.Uint16(lump) != 3 {
		return fmt.Errorf("sound %s: unknown format", name)
	}
	rate := binary.LittleEndian.Uint16(lump[2:])
	n := int(binary.LittleEndian.Uint32(lump[4:]))
	samples := lump[8:]
	if n > len(samples) {
		n = len(samples)
	}
	samples = samples[:n]
	// DMX pads 16 samples at either end
	if len(samples) > 32 {
		samples = samples[16 : len(samples)-16]
	}
	wav := makeWAV(samples, int(rate))
	rw, err := sdl.RWFromMem(wav)
	if err != nil {
		return err
	}
	c, err := mix.LoadWAVRW(rw, true)
	if err != nil {
		return err
	}
	p.chunks[name] = c
	return nil
}

func makeWAV(samples []byte, rate int) []byte {
	var b bytes.Buffer
	le := binary.LittleEndian
	b.WriteString("RIFF")
	binary.Write(&b, le, uint32(36+len(samples)))
	b.WriteString("WAVEfmt ")
	binary.Write(&b, le, []uint32{16})
	binary.Write(&b, le, []uint16{1, 1})
	binary.Write(&b, le, []uint32{uint32(rate), uint32(rate)})
	binary.Write(&b, le, []uint16{1, 8})
	b.WriteString("data")
	binary.Write(&b, le, uint32(len(samples)))
	b.Write(samples)
	return b.Bytes()
}

// PlaySound: vol 0..127, sep 0 (left) .. 255 (right).
func (p *Platform) PlaySound(name string, channel, vol, sep int) {
	c := p.chunks[name]
	if c == nil {
		return
	}
	mix.HaltChannel(channel)
	p.UpdateSound(channel, vol, sep)
	c.Play(channel, 0)
}

func (p *Platform) UpdateSound(channel, vol, sep int) {
	if !p.audio {
		return
	}
	mix.Volume(channel, clamp(vol, 0, 127)*p.sfxVol/15)
	sep = clamp(sep, 0, 255)
	mix.SetPanning(channel, uint8(255-sep), uint8(sep))
}

func (p *Platform) StopSound(channel int) {
	if p.audio {
		mix.HaltChannel(channel)
	}
}

func (p *Platform) SoundPlaying(channel int) bool {
	return p.audio && mix.Playing(channel) != 0
}

func (p *Platform) PlayMusic(mid []byte, loop bool) error {
	if !p.audio || p.noMusic {
		return nil
	}
	p.StopMusic()
	rw, err := sdl.RWFromMem(mid)
	if err != nil {
		return err
	}
	m, err := mix.LoadMUSTypeRW(rw, mix.MID, 1)
	if err != nil {
		return err
	}
	p.music, p.musicMem = m, mid
	loops := 1
	if loop {
		loops = -1
	}
	return m.Play(loops)
}

func (p *Platform) StopMusic() {
	if p.music == nil {
		return
	}
	mix.HaltMusic()
	p.music.Free()
	p.music, p.musicMem = nil, nil
}

// SetVolumes takes 0..15.
func (p *Platform) SetVolumes(sfx, music int) {
	if !p.audio {
		return
	}
	p.sfxVol = clamp(sfx, 0, 15)
	mix.VolumeMusic(clamp(music, 0, 15) * 128 / 15)
}

func clamp(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}
