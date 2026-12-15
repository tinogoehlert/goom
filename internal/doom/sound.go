package doom

import (
	"fmt"
	"os"
	"strings"

	. "github.com/tinogoehlert/goom/internal/fixed"
	"github.com/tinogoehlert/goom/internal/game"
	"github.com/tinogoehlert/goom/internal/music"
	"github.com/tinogoehlert/goom/internal/platform"
	"github.com/tinogoehlert/goom/internal/wad"
)

const (
	soundChannels = 8
	clipDist      = 1200 * One
	closeDist     = 200 * One
	stereoSwing   = 96 * One
)

// soundLinks: sounds that reuse another lump.
var soundLinks = map[string]string{"chgun": "pistol"}

type channel struct {
	origin *game.Mobj
	name   string
}

type sounds struct {
	p        *platform.Platform
	arch     *wad.Archive
	loaded   map[string]bool
	chans    [soundChannels]channel
	next     int
	listener *game.Mobj
	song     string
	musicErr bool
}

func newSounds(p *platform.Platform, a *wad.Archive) *sounds {
	return &sounds{p: p, arch: a, loaded: map[string]bool{}}
}

func (s *sounds) load(name string) bool {
	if ok, seen := s.loaded[name]; seen {
		return ok
	}
	lump := "DS" + strings.ToUpper(name)
	if !s.arch.Has(lump) {
		if l, ok := soundLinks[name]; ok {
			lump = "DS" + strings.ToUpper(l)
		}
	}
	ok := false
	if s.arch.Has(lump) {
		ok = s.p.LoadSound(name, s.arch.Lump(lump)) == nil
	}
	s.loaded[name] = ok
	return ok
}

func (s *sounds) params(origin *game.Mobj) (vol, sep int, ok bool) {
	l := s.listener
	if origin == nil || l == nil || origin == l {
		return 127, 128, true
	}
	adx, ady := Abs(l.X-origin.X), Abs(l.Y-origin.Y)
	dist := adx + ady - min(adx, ady)/2
	if dist > clipDist {
		return 0, 0, false
	}
	angle := PointToAngle2(l.X, l.Y, origin.X, origin.Y) - l.Angle
	sep = 128 - Mul(stereoSwing, Sin(angle)).Int()
	if dist < closeDist {
		vol = 127
	} else {
		vol = 127 * (clipDist - dist).Int() / (clipDist - closeDist).Int()
	}
	return vol, sep, vol > 0
}

func (s *sounds) StartSound(origin *game.Mobj, name string) {
	if s.p == nil || !s.p.HasAudio() || !s.load(name) {
		return
	}
	vol, sep, ok := s.params(origin)
	if !ok {
		return
	}
	ch := -1
	for i := range s.chans {
		if origin != nil && s.chans[i].origin == origin {
			ch = i
			break
		}
	}
	if ch < 0 {
		for i := range s.chans {
			if !s.p.SoundPlaying(i) {
				ch = i
				break
			}
		}
	}
	if ch < 0 {
		ch = s.next
		s.next = (s.next + 1) % soundChannels
	}
	s.chans[ch] = channel{origin: origin, name: name}
	s.p.PlaySound(name, ch, vol, sep)
}

func (s *sounds) StopSound(origin *game.Mobj) {
	for i := range s.chans {
		if s.chans[i].origin == origin {
			s.p.StopSound(i)
			s.chans[i] = channel{}
		}
	}
}

// local plays a UI sound.
func (s *sounds) local(name string) { s.StartSound(nil, name) }

// update follows moving sound sources.
func (s *sounds) update(listener *game.Mobj) {
	s.listener = listener
	if s.p == nil || !s.p.HasAudio() {
		return
	}
	for i := range s.chans {
		c := &s.chans[i]
		if c.origin == nil || c.origin == listener {
			continue
		}
		if !s.p.SoundPlaying(i) {
			*c = channel{}
			continue
		}
		vol, sep, ok := s.params(c.origin)
		if !ok {
			s.p.StopSound(i)
			*c = channel{}
			continue
		}
		s.p.UpdateSound(i, vol, sep)
	}
}

func (s *sounds) stopAll() {
	for i := range s.chans {
		s.p.StopSound(i)
		s.chans[i] = channel{}
	}
}

// playMusic plays D_<name> unless it is already playing.
func (s *sounds) playMusic(name string, loop bool) {
	if s.p == nil || name == s.song {
		return
	}
	s.song = name
	lump := "D_" + strings.ToUpper(name)
	if !s.arch.Has(lump) {
		s.p.StopMusic()
		return
	}
	mid, err := music.ToMIDI(s.arch.Lump(lump))
	if err != nil {
		s.p.StopMusic()
		return
	}
	if err := s.p.PlayMusic(mid, loop); err != nil && !s.musicErr {
		s.musicErr = true // report once, not for every level
		fmt.Fprintln(os.Stderr, "goom: music:", err)
	}
}

var doom2Music = []string{
	"runnin", "stalks", "countd", "betwee", "doom", "the_da", "shawn", "ddtblu",
	"in_cit", "dead", "stlks2", "theda2", "doom2", "ddtbl2", "runni2", "dead2",
	"stlks3", "romero", "shawn2", "messag", "count2", "ddtbl3", "ampie", "theda3",
	"adrian", "messg2", "romer2", "tense", "shawn3", "openin", "evil", "ultima",
}

var e4Music = []string{"e3m4", "e3m2", "e3m3", "e1m5", "e2m7", "e2m4", "e2m6", "e2m5", "e1m9"}

func levelMusic(mode game.GameMode, episode, mapNum int) string {
	switch {
	case mode == game.Commercial:
		if mapNum >= 1 && mapNum <= len(doom2Music) {
			return doom2Music[mapNum-1]
		}
		return "runnin"
	case episode == 4:
		return e4Music[(mapNum-1)%9]
	default:
		return "e" + string(rune('0'+episode)) + "m" + string(rune('0'+mapNum))
	}
}
