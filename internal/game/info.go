package game

import (
	"bufio"
	_ "embed"
	"fmt"
	"strconv"
	"strings"

	. "github.com/tinogoehlert/goom/internal/fixed"
)

// Frame flags.
const (
	FFFullBright = 0x8000
	FFFrameMask  = 0x7fff
)

// Mobj flags.
const (
	MFSpecial      = 1 << iota // call touchSpecialThing when touched
	MFSolid                    // blocks
	MFShootable                // can be hit
	MFNoSector                 // not linked into sector thing lists (invisible)
	MFNoBlockmap               // not linked into the blockmap (inert)
	MFAmbush                   // only wake on sight, not sound
	MFJustHit                  // will try to attack right back
	MFJustAttacked             // take at least one step before attacking
	MFSpawnCeiling             // hang from the ceiling
	MFNoGravity                // does not fall
	MFDropOff                  // may step off ledges
	MFPickup                   // picks up items
	MFNoClip                   // walks through walls
	MFSlide                    // player: slides along walls
	MFFloat                    // may change z when chasing
	MFTeleport                 // do not cross lines or check heights
	MFMissile                  // projectile
	MFDropped                  // dropped by a monster
	MFShadow                   // partial invisibility
	MFNoBlood                  // puffs instead of blood
	MFCorpse                   // slides down steps
	MFInFloat                  // floating to a height
	MFCountKill                // counts towards kill percentage
	MFCountItem                // counts towards item percentage
	MFSkullFly                 // lost soul charging
	MFNotDMatch                // not spawned in deathmatch
)

// ActionFunc is a state action for things.
type ActionFunc func(w *World, mo *Mobj)

// PspActionFunc is a state action for weapon sprites.
type PspActionFunc func(w *World, p *Player, psp *PSprite)

// State is a frame of an animation sequence.
type State struct {
	Name      string
	Sprite    int
	Frame     int
	Tics      int
	Action    ActionFunc
	PspAction PspActionFunc
	Next      *State
}

// MobjInfo defines a thing type.
type MobjInfo struct {
	Name         string
	DoomEdNum    int
	Spawn        *State
	Health       int
	See          *State
	SeeSound     string
	ReactionTime int
	AttackSound  string
	Pain         *State
	PainChance   int
	PainSound    string
	Melee        *State
	Missile      *State
	Death        *State
	XDeath       *State
	DeathSound   string
	Speed        Fixed
	Radius       Fixed
	Height       Fixed
	Mass         int
	Damage       int
	ActiveSound  string
	Flags        int
	Raise        *State
}

//go:embed data/states.txt
var statesTxt string

// SpriteNames lists the sprite prefixes in the order used by State.Sprite.
var SpriteNames []string

var (
	states     []*State
	stateIndex = map[string]*State{}
	mobjInfo   []*MobjInfo
)

// st panics on unknown names to catch table typos.
func st(name string) *State {
	if name == "" {
		return nil
	}
	s, ok := stateIndex[name]
	if !ok {
		panic("unknown state " + name)
	}
	return s
}

func init() {
	spriteIdx := map[string]int{}
	type pending struct {
		s         *State
		next, act string
	}
	var todo []pending
	sc := bufio.NewScanner(strings.NewReader(statesTxt))
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || line[0] == '#' {
			continue
		}
		f := strings.Fields(line)
		if len(f) != 6 {
			panic(fmt.Sprintf("states.txt: bad line %q", line))
		}
		spr, ok := spriteIdx[f[1]]
		if !ok {
			spr = len(SpriteNames)
			spriteIdx[f[1]] = spr
			SpriteNames = append(SpriteNames, f[1])
		}
		frame := int(f[2][0] - 'A')
		if strings.HasSuffix(f[2], "*") {
			frame |= FFFullBright
		}
		tics, err := strconv.Atoi(f[3])
		if err != nil {
			panic(err)
		}
		s := &State{Name: f[0], Sprite: spr, Frame: frame, Tics: tics}
		states = append(states, s)
		stateIndex[s.Name] = s
		todo = append(todo, pending{s, f[5], f[4]})
	}
	for _, p := range todo {
		p.s.Next = st(p.next)
		if p.act == "-" {
			continue
		}
		if a, ok := mobjActions[p.act]; ok {
			p.s.Action = a
		} else if a, ok := pspActions[p.act]; ok {
			p.s.PspAction = a
		} else {
			panic("unknown action " + p.act)
		}
	}
	buildMobjInfo()
}

func StateByName(name string) *State { return stateIndex[name] }
