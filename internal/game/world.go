package game

import (
	"fmt"
	"slices"
	"strings"

	. "github.com/tinogoehlert/goom/internal/fixed"
	"github.com/tinogoehlert/goom/internal/gfx"
	"github.com/tinogoehlert/goom/internal/wad"
)

// Game constants.
const (
	TicRate      = 35
	Gravity      = One
	MaxMove      = 30 * One
	StopSpeed    = 0x1000
	Friction     = 0xe800
	FloatSpeed   = 4 * One
	ViewHeight   = 41 * One
	MaxRadius    = 32 * One
	OnFloorZ     = Min
	OnCeilingZ   = Max
	UseRange     = 64 * One
	MeleeRange   = 64 * One
	MissileRange = 32 * 64 * One
)

// Skill levels.
const (
	SkillBaby = iota
	SkillEasy
	SkillMedium
	SkillHard
	SkillNightmare
)

// GameMode describes which IWAD is loaded.
type GameMode int

// Game modes.
const (
	Shareware GameMode = iota
	Registered
	Retail
	Commercial
)

func DetectMode(a *wad.Archive) GameMode {
	switch {
	case a.Has("MAP01"):
		return Commercial
	case a.Has("E4M1"):
		return Retail
	case a.Has("E2M1"):
		return Registered
	default:
		return Shareware
	}
}

// thinker is anything that runs once per tic.
type thinker interface {
	think(w *World)
	removed() bool
	remove()
}

type thinkerBase struct{ dead bool }

func (t *thinkerBase) removed() bool { return t.dead }
func (t *thinkerBase) remove()       { t.dead = true }

type SoundSink interface {
	StartSound(origin *Mobj, name string)
	StopSound(origin *Mobj)
}

type nopSound struct{}

func (nopSound) StartSound(*Mobj, string) {}
func (nopSound) StopSound(*Mobj)          {}

type World struct {
	Level     *Level
	Gfx       *gfx.Data
	Arch      *wad.Archive
	Mode      GameMode
	Skill     int
	Episode   int
	Map       int
	LevelTime int

	// map info from UMAPINFO, set before the first tick
	Sky           string // sky texture, "" for the default
	NoBossActions bool   // boss deaths do nothing

	// Player is the console player, the one whose view is shown.
	Players    [MaxPlayers]*Player
	Player     *Player
	NetGame    bool
	Deathmatch int // 0 cooperative, 1 deathmatch (weapons stay), 2 altdeath (items respawn)
	Sound      SoundSink
	Hooks      Hooks // optional, see ext.go

	TotalKills, TotalItems, TotalSecrets int
	ExitLevel                            bool
	SecretExit                           bool
	NoMonsters                           bool
	FastMonsters                         bool
	RespawnMonsters                      bool

	thinkers   []thinker
	rndIndex   int
	validCount int
	mp         mapState

	buttons      []*button
	animations   []anim
	scrollLines  []*Line
	brainTargets []*Mobj
	brainTarget  int
	brainEasy    bool
	playerStarts [MaxPlayers]MapThing
	hasStart     [MaxPlayers]bool
	dmStarts     []MapThing
	bodyQueue    []*Mobj
	itemQueue    []itemRespawn
}

type Flags struct {
	NoMonsters, Fast, Respawn bool
}

const MaxPlayers = 4

type Config struct {
	Mode       GameMode
	Episode    int
	Map        int
	Skill      int
	Flags      Flags
	NetGame    bool
	Deathmatch int
	// nil slots are empty; with none, slot 0 gets a new player
	Players [MaxPlayers]*Player
	Console int // the local player
}

func SinglePlayer(mode GameMode, episode, mapNum, skill int, p *Player, fl Flags) Config {
	c := Config{Mode: mode, Episode: episode, Map: mapNum, Skill: skill, Flags: fl}
	c.Players[0] = p
	return c
}

// newWorld loads the geometry without spawning things.
func newWorld(a *wad.Archive, g *gfx.Data, cfg Config, snd SoundSink) (*World, error) {
	fl := cfg.Flags
	w := &World{Arch: a, Gfx: g, Mode: cfg.Mode, Episode: cfg.Episode, Map: cfg.Map, Skill: cfg.Skill, Sound: snd,
		NoMonsters: fl.NoMonsters, FastMonsters: fl.Fast, RespawnMonsters: fl.Respawn,
		NetGame: cfg.NetGame, Deathmatch: cfg.Deathmatch, Players: cfg.Players}
	if snd == nil {
		w.Sound = nopSound{}
	}
	if cfg.Skill == SkillNightmare {
		w.FastMonsters, w.RespawnMonsters = true, true
	}
	lvl, err := LoadLevel(a, g, w.MapName())
	if err != nil {
		return nil, err
	}
	w.Level = lvl
	if w.Players == [MaxPlayers]*Player{} {
		w.Players[0] = NewPlayer()
	}
	for i, p := range w.Players {
		if p != nil {
			p.Num = i
			p.KillCount, p.ItemCount, p.SecretCount = 0, 0, 0
		}
	}
	if cfg.Console < 0 || cfg.Console >= MaxPlayers || w.Players[cfg.Console] == nil {
		return nil, fmt.Errorf("console player %d is not in the game", cfg.Console)
	}
	w.Player = w.Players[cfg.Console]
	w.setFastMonsters(w.FastMonsters)
	w.initAnimations()
	return w, nil
}

func NewWorld(a *wad.Archive, g *gfx.Data, cfg Config, snd SoundSink) (*World, error) {
	w, err := newWorld(a, g, cfg, snd)
	if err != nil {
		return nil, err
	}
	lvl := w.Level
	for i := range lvl.Things {
		w.spawnMapThing(&lvl.Things[i])
	}
	if w.Deathmatch != 0 {
		for i, p := range w.Players {
			if p != nil {
				w.dmSpawnPlayer(i)
			}
		}
	}
	for i, p := range w.Players {
		if p == nil || p.Mo != nil {
			continue
		}
		w.respawnSomewhere(i) // the map has no start for this slot
		if p.Mo == nil {
			return nil, fmt.Errorf("map %s has no start for player %d", w.MapName(), i+1)
		}
	}
	w.spawnSpecials()
	return w, nil
}

func (w *World) MapName() string { return MapName(w.Mode, w.Episode, w.Map) }

func MapName(mode GameMode, episode, mapNum int) string {
	if mode == Commercial {
		return fmt.Sprintf("MAP%02d", mapNum)
	}
	return fmt.Sprintf("E%dM%d", episode, mapNum)
}

func (w *World) SkyTexture() string {
	if w.Sky != "" {
		return w.Sky
	}
	if w.Mode == Commercial {
		switch {
		case w.Map < 12:
			return "SKY1"
		case w.Map < 21:
			return "SKY2"
		default:
			return "SKY3"
		}
	}
	if w.Episode >= 1 && w.Episode <= 4 {
		return fmt.Sprintf("SKY%d", w.Episode)
	}
	return "SKY1"
}

func (w *World) InvulnerabilitySky() bool { return false }

func (w *World) addThinker(t thinker) { w.thinkers = append(w.thinkers, t) }

// Tick runs one tic. cmds[i] is player i's input.
func (w *World) Tick(cmds ...TicCmd) {
	w.savePrev()
	for i, p := range w.Players {
		if p == nil {
			continue
		}
		p.Cmd = TicCmd{}
		if i < len(cmds) {
			p.Cmd = cmds[i]
		}
		if w.NetGame && p.State == PlayerReborn {
			w.rebornPlayer(i)
		}
	}
	for _, p := range w.Players {
		if p != nil {
			w.playerThink(p)
		}
	}
	for i := 0; i < len(w.thinkers); i++ {
		if t := w.thinkers[i]; !t.removed() {
			t.think(w)
		}
	}
	w.thinkers = slices.DeleteFunc(w.thinkers, thinker.removed)
	w.updateSpecials()
	w.respawnItems()
	w.LevelTime++
}

// The fixed table keeps the simulation deterministic.
var rndTable = func() [256]byte {
	var t [256]byte
	perm := make([]int, 256)
	for i := range perm {
		perm[i] = i
	}
	seed := uint32(0x9e3779b9)
	for i := 255; i > 0; i-- {
		seed = seed*1664525 + 1013904223
		j := int(seed>>8) % (i + 1)
		perm[i], perm[j] = perm[j], perm[i]
	}
	for i := range t {
		t[i] = byte(perm[i])
	}
	return t
}()

// Random returns 0..255.
func (w *World) Random() int {
	w.rndIndex = (w.rndIndex + 1) & 0xff
	return int(rndTable[w.rndIndex])
}

var menuRnd int

// MRandom is for effects outside the simulation.
func MRandom() int {
	menuRnd = (menuRnd + 1) & 0xff
	return int(rndTable[menuRnd])
}

func (w *World) Mobjs(fn func(*Mobj)) {
	for _, t := range w.thinkers {
		if mo, ok := t.(*Mobj); ok && !mo.dead {
			fn(mo)
		}
	}
}

func (w *World) startSound(origin *Mobj, name string) {
	if name != "" {
		w.Sound.StartSound(origin, name)
	}
}

func (w *World) setFastMonsters(fast bool) {
	// fast monsters: halve the tics of the demon states and speed up projectiles
	for _, s := range states {
		if strings.HasPrefix(s.Name, "SARG_RUN") || strings.HasPrefix(s.Name, "SARG_ATK") || strings.HasPrefix(s.Name, "SARG_PAIN") {
			if fast && s.Tics != 1 {
				if _, ok := origTics[s]; !ok {
					origTics[s] = s.Tics
				}
				s.Tics = max(1, origTics[s]/2)
			} else if !fast {
				if t, ok := origTics[s]; ok {
					s.Tics = t
				}
			}
		}
	}
	for _, t := range []MobjType{MTBruiserShot, MTHeadShot, MTTroopShot} {
		mi := mobjInfo[t]
		base := map[MobjType]Fixed{MTBruiserShot: 15 * One, MTHeadShot: 10 * One, MTTroopShot: 10 * One}[t]
		if fast {
			mi.Speed = map[MobjType]Fixed{MTBruiserShot: 20 * One, MTHeadShot: 20 * One, MTTroopShot: 20 * One}[t]
		} else {
			mi.Speed = base
		}
	}
}

var origTics = map[*State]int{}
