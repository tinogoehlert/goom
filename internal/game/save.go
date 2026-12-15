package game

import (
	"bufio"
	"compress/gzip"
	"encoding/gob"
	"errors"
	"fmt"
	"io"
	"time"

	. "github.com/tinogoehlert/goom/internal/fixed"
	"github.com/tinogoehlert/goom/internal/gfx"
	"github.com/tinogoehlert/goom/internal/wad"
)

// A save holds the mutable level state on top of the WAD's map data, so it
// only loads with the same WADs. Pointers are stored as indices.

const (
	saveMagic   = "GOOMSAVE"
	saveVersion = 1
)

type SaveInfo struct {
	Magic       string
	Version     int
	Description string
	Time        time.Time
	Mode        GameMode
	Episode     int
	Map         int
	Skill       int
	LevelTime   int
}

type sectorRec struct {
	FloorHeight, CeilingHeight Fixed
	FloorPic, CeilingPic       int
	LightLevel                 int
	Special, Tag               int
	SoundTraversed             int
	SoundTarget                int
}

type lineRec struct {
	Flags, Special, Tag int
}

type sideRec struct {
	TextureOffset, RowOffset              Fixed
	TopTexture, BottomTexture, MidTexture int
}

type mobjRec struct {
	X, Y, Z                 Fixed
	Angle                   Angle
	Sprite, Frame           int
	FloorZ, CeilingZ        Fixed
	Radius, Height          Fixed
	MomX, MomY, MomZ        Fixed
	Type                    MobjType
	Tics                    int
	State                   string
	Flags, Health           int
	MoveDir, MoveCount      int
	Target, Tracer          int
	ReactionTime, Threshold int
	IsPlayer                bool
	LastLook                int
	SpawnPoint              MapThing
	Translation             int
	Tag                     string
}

type doorRec struct {
	Type                          doorType
	Sector                        int
	TopHeight, Speed              Fixed
	Direction, TopWait, Countdown int
}

type floorRec struct {
	Type                       floorType
	Crush                      bool
	Sector                     int
	Direction, NewSpecial, Tex int
	Dest, Speed                Fixed
}

type ceilingRec struct {
	Type                    ceilingType
	Sector                  int
	Bottom, Top, Speed      Fixed
	Crush                   bool
	Direction, OldDirection int
	Tag                     int
}

type platRec struct {
	Type              platType
	Sector            int
	Speed, Low, High  Fixed
	Wait, Count       int
	Status, OldStatus platStatus
	Crush             bool
	Tag               int
}

type lightRec struct {
	Kind               int // 0 fire flicker, 1 flash, 2 strobe, 3 glow
	Sector             int
	Count              int
	MinLight, MaxLight int
	A, B               int // maxTime/minTime, darkTime/brightTime, direction
}

// thinkerRec holds exactly one of its fields.
type thinkerRec struct {
	Mobj    *mobjRec
	Door    *doorRec
	Floor   *floorRec
	Ceiling *ceilingRec
	Plat    *platRec
	Light   *lightRec
}

type psprRec struct {
	State  string
	Tics   int
	SX, SY Fixed
}

type playerRec struct {
	State                             PlayerState
	ViewZ, ViewHeight                 Fixed
	DeltaViewHeight, Bob              Fixed
	Health, ArmorPoints, ArmorType    int
	Powers                            [NumPowers]int
	Cards                             [NumCards]bool
	Backpack                          bool
	ReadyWeapon, PendingWeapon        WeaponType
	WeaponOwned                       [NumWeapons]bool
	Ammo, MaxAmmo                     [NumAmmo]int
	AttackDown, UseDown               bool
	Cheats, Refire                    int
	KillCount, ItemCount, SecretCount int
	DamageCount, BonusCount           int
	Attacker                          int
	ExtraLight, FixedColormap         int
	PSprites                          [NumPSprites]psprRec
	DidSecret, OnGround               bool
	Frags                             [MaxPlayers]int
}

type buttonRec struct {
	Line    int
	Where   buttonWhere
	Texture int
	Timer   int
}

type saveBody struct {
	Sectors []sectorRec
	Lines   []lineRec
	Sides   []sideRec
	Thinker []thinkerRec
	Player  playerRec

	LevelTime                            int
	TotalKills, TotalItems, TotalSecrets int
	NoMonsters, FastMonsters, Respawn    bool
	RndIndex, MenuRnd                    int
	Buttons                              []buttonRec
	BrainTargets                         []int
	BrainTarget                          int
	BrainEasy                            bool
	PlayerStarts                         [MaxPlayers]MapThing
	HasStart                             [MaxPlayers]bool
	DMStarts                             []MapThing
	BodyQueue                            []int
}

func stateName(s *State) string {
	if s == nil {
		return ""
	}
	return s.Name
}

func stateFor(name string) (*State, error) {
	if name == "" {
		return nil, nil
	}
	if s := StateByName(name); s != nil {
		return s, nil
	}
	return nil, fmt.Errorf("save: unknown state %q", name)
}

func (w *World) Save(out io.Writer, description string) error {
	zw := gzip.NewWriter(out)
	enc := gob.NewEncoder(zw)
	info := SaveInfo{Magic: saveMagic, Version: saveVersion, Description: description, Time: time.Now(),
		Mode: w.Mode, Episode: w.Episode, Map: w.Map, Skill: w.Skill, LevelTime: w.LevelTime}
	if err := enc.Encode(info); err != nil {
		return err
	}
	if err := enc.Encode(w.snapshot()); err != nil {
		return err
	}
	return zw.Close()
}

func (w *World) snapshot() *saveBody {
	lvl := w.Level
	// mobj references are 1-based positions in the list of live mobjs
	ref := map[*Mobj]int{}
	w.Mobjs(func(mo *Mobj) { ref[mo] = len(ref) + 1 })
	mref := func(mo *Mobj) int { return ref[mo] }
	secIndex := func(s *Sector) int { return s.ID }

	b := &saveBody{
		LevelTime: w.LevelTime, TotalKills: w.TotalKills, TotalItems: w.TotalItems, TotalSecrets: w.TotalSecrets,
		NoMonsters: w.NoMonsters, FastMonsters: w.FastMonsters, Respawn: w.RespawnMonsters,
		RndIndex: w.rndIndex, MenuRnd: menuRnd, BrainTarget: w.brainTarget, BrainEasy: w.brainEasy,
		PlayerStarts: w.playerStarts, HasStart: w.hasStart, DMStarts: w.dmStarts,
	}
	for i := range lvl.Sectors {
		s := &lvl.Sectors[i]
		b.Sectors = append(b.Sectors, sectorRec{s.FloorHeight, s.CeilingHeight, s.FloorPic, s.CeilingPic,
			s.LightLevel, s.Special, s.Tag, s.SoundTraversed, mref(s.SoundTarget)})
	}
	for i := range lvl.Lines {
		l := &lvl.Lines[i]
		b.Lines = append(b.Lines, lineRec{l.Flags, l.Special, l.Tag})
	}
	for i := range lvl.Sides {
		s := &lvl.Sides[i]
		b.Sides = append(b.Sides, sideRec{s.TextureOffset, s.RowOffset, s.TopTexture, s.BottomTexture, s.MidTexture})
	}
	for _, t := range w.thinkers {
		if t.removed() {
			continue
		}
		var r thinkerRec
		switch t := t.(type) {
		case *Mobj:
			r.Mobj = &mobjRec{X: t.X, Y: t.Y, Z: t.Z, Angle: t.Angle, Sprite: t.Sprite, Frame: t.Frame,
				FloorZ: t.FloorZ, CeilingZ: t.CeilingZ, Radius: t.Radius, Height: t.Height,
				MomX: t.MomX, MomY: t.MomY, MomZ: t.MomZ, Type: t.Type, Tics: t.Tics, State: stateName(t.State),
				Flags: t.Flags, Health: t.Health, MoveDir: t.MoveDir, MoveCount: t.MoveCount,
				Target: mref(t.Target), Tracer: mref(t.Tracer), ReactionTime: t.ReactionTime, Threshold: t.Threshold,
				IsPlayer: t.Player != nil, LastLook: t.LastLook, SpawnPoint: t.SpawnPoint, Translation: t.Translation, Tag: t.Tag}
		case *door:
			r.Door = &doorRec{t.typ, secIndex(t.sector), t.topHeight, t.speed, t.direction, t.topWait, t.countdown}
		case *floorMove:
			r.Floor = &floorRec{t.typ, t.crush, secIndex(t.sector), t.direction, t.newSpecial, t.texture, t.dest, t.speed}
		case *ceiling:
			r.Ceiling = &ceilingRec{t.typ, secIndex(t.sector), t.bottom, t.top, t.speed, t.crush, t.direction, t.oldDirection, t.tag}
		case *plat:
			r.Plat = &platRec{t.typ, secIndex(t.sector), t.speed, t.low, t.high, t.wait, t.count, t.status, t.oldStatus, t.crush, t.tag}
		case *fireFlicker:
			r.Light = &lightRec{0, secIndex(t.sector), t.count, t.minLight, t.maxLight, 0, 0}
		case *lightFlash:
			r.Light = &lightRec{1, secIndex(t.sector), t.count, t.minLight, t.maxLight, t.maxTime, t.minTime}
		case *strobe:
			r.Light = &lightRec{2, secIndex(t.sector), t.count, t.minLight, t.maxLight, t.darkTime, t.brightTime}
		case *glow:
			r.Light = &lightRec{3, secIndex(t.sector), 0, t.minLight, t.maxLight, t.direction, 0}
		default:
			panic(fmt.Sprintf("save: unknown thinker %T", t))
		}
		b.Thinker = append(b.Thinker, r)
	}
	p := w.Player
	pr := playerRec{State: p.State, ViewZ: p.ViewZ, ViewHeight: p.ViewHeight, DeltaViewHeight: p.DeltaViewHeight, Bob: p.Bob,
		Health: p.Health, ArmorPoints: p.ArmorPoints, ArmorType: p.ArmorType, Powers: p.Powers, Cards: p.Cards,
		Backpack: p.Backpack, ReadyWeapon: p.ReadyWeapon, PendingWeapon: p.PendingWeapon, WeaponOwned: p.WeaponOwned,
		Ammo: p.Ammo, MaxAmmo: p.MaxAmmo, AttackDown: p.AttackDown, UseDown: p.UseDown, Cheats: p.Cheats, Refire: p.Refire,
		KillCount: p.KillCount, ItemCount: p.ItemCount, SecretCount: p.SecretCount,
		DamageCount: p.DamageCount, BonusCount: p.BonusCount, Attacker: mref(p.Attacker),
		ExtraLight: p.ExtraLight, FixedColormap: p.FixedColormap, DidSecret: p.DidSecret, OnGround: p.onGround, Frags: p.Frags}
	for i, ps := range p.PSprites {
		pr.PSprites[i] = psprRec{stateName(ps.State), ps.Tics, ps.SX, ps.SY}
	}
	b.Player = pr
	for _, bt := range w.buttons {
		b.Buttons = append(b.Buttons, buttonRec{bt.line.ID, bt.where, bt.texture, bt.timer})
	}
	for _, m := range w.brainTargets {
		b.BrainTargets = append(b.BrainTargets, mref(m))
	}
	for _, m := range w.bodyQueue {
		b.BodyQueue = append(b.BodyQueue, mref(m))
	}
	return b
}

func ReadSaveInfo(in io.Reader) (SaveInfo, error) {
	var info SaveInfo
	zr, err := gzip.NewReader(bufio.NewReader(in))
	if err != nil {
		return info, err
	}
	if err := gob.NewDecoder(zr).Decode(&info); err != nil {
		return info, err
	}
	if info.Magic != saveMagic {
		return info, errors.New("not a goom save game")
	}
	if info.Version != saveVersion {
		return info, fmt.Errorf("save game version %d is not supported", info.Version)
	}
	return info, nil
}

// LoadWorld overwrites p with the saved player.
func LoadWorld(in io.Reader, a *wad.Archive, g *gfx.Data, p *Player, snd SoundSink) (*World, error) {
	zr, err := gzip.NewReader(bufio.NewReader(in))
	if err != nil {
		return nil, err
	}
	dec := gob.NewDecoder(zr)
	var info SaveInfo
	if err := dec.Decode(&info); err != nil {
		return nil, err
	}
	if info.Magic != saveMagic || info.Version != saveVersion {
		return nil, errors.New("not a compatible goom save game")
	}
	if info.Mode != DetectMode(a) {
		return nil, errors.New("save game belongs to a different game")
	}
	var b saveBody
	if err := dec.Decode(&b); err != nil {
		return nil, fmt.Errorf("save: %w", err)
	}
	*p = Player{}
	w, err := newWorld(a, g, SinglePlayer(info.Mode, info.Episode, info.Map, info.Skill, p, Flags{}), snd)
	if err != nil {
		return nil, err
	}
	if err := w.restore(&b); err != nil {
		return nil, err
	}
	return w, nil
}

func (w *World) restore(b *saveBody) error {
	lvl := w.Level
	if len(b.Sectors) != len(lvl.Sectors) || len(b.Lines) != len(lvl.Lines) || len(b.Sides) != len(lvl.Sides) {
		return errors.New("save game does not match the map in the WAD")
	}
	sector := func(i int) (*Sector, error) {
		if i < 0 || i >= len(lvl.Sectors) {
			return nil, errors.New("save: bad sector index")
		}
		return &lvl.Sectors[i], nil
	}
	for i := range lvl.Lines {
		r := b.Lines[i]
		l := &lvl.Lines[i]
		l.Flags, l.Special, l.Tag = r.Flags, r.Special, r.Tag
	}
	for i := range lvl.Sides {
		r := b.Sides[i]
		s := &lvl.Sides[i]
		s.TextureOffset, s.RowOffset, s.TopTexture, s.BottomTexture, s.MidTexture =
			r.TextureOffset, r.RowOffset, r.TopTexture, r.BottomTexture, r.MidTexture
	}
	for i := range lvl.Sectors {
		r := b.Sectors[i]
		s := &lvl.Sectors[i]
		s.FloorHeight, s.CeilingHeight, s.FloorPic, s.CeilingPic = r.FloorHeight, r.CeilingHeight, r.FloorPic, r.CeilingPic
		s.LightLevel, s.Special, s.Tag, s.SoundTraversed = r.LightLevel, r.Special, r.Tag, r.SoundTraversed
	}

	w.LevelTime, w.TotalKills, w.TotalItems, w.TotalSecrets = b.LevelTime, b.TotalKills, b.TotalItems, b.TotalSecrets
	w.NoMonsters, w.RespawnMonsters = b.NoMonsters, b.Respawn
	w.SetFastMonsters(b.FastMonsters)
	w.rndIndex, menuRnd = b.RndIndex, b.MenuRnd
	w.playerStarts, w.hasStart, w.dmStarts = b.PlayerStarts, b.HasStart, b.DMStarts

	// first pass: create all mobjs so references can be resolved
	var mobjs []*Mobj
	p := w.Player
	for _, r := range b.Thinker {
		switch {
		case r.Mobj != nil:
			m := r.Mobj
			if m.Type < 0 || int(m.Type) >= len(mobjInfo) {
				return errors.New("save: bad mobj type")
			}
			st, err := stateFor(m.State)
			if err != nil {
				return err
			}
			mo := &Mobj{X: m.X, Y: m.Y, Z: m.Z, Angle: m.Angle, Sprite: m.Sprite, Frame: m.Frame,
				FloorZ: m.FloorZ, CeilingZ: m.CeilingZ, Radius: m.Radius, Height: m.Height,
				MomX: m.MomX, MomY: m.MomY, MomZ: m.MomZ, Type: m.Type, Info: mobjInfo[m.Type], Tics: m.Tics, State: st,
				Flags: m.Flags, Health: m.Health, MoveDir: m.MoveDir, MoveCount: m.MoveCount,
				ReactionTime: m.ReactionTime, Threshold: m.Threshold, LastLook: m.LastLook, SpawnPoint: m.SpawnPoint, Translation: m.Translation, Tag: m.Tag}
			if m.IsPlayer {
				mo.Player = p
				p.Mo = mo
			}
			w.setThingPosition(mo)
			w.addThinker(mo)
			mobjs = append(mobjs, mo)
		case r.Door != nil:
			d := r.Door
			s, err := sector(d.Sector)
			if err != nil {
				return err
			}
			t := &door{typ: d.Type, sector: s, topHeight: d.TopHeight, speed: d.Speed, direction: d.Direction, topWait: d.TopWait, countdown: d.Countdown}
			s.SpecialData = t
			w.addThinker(t)
		case r.Floor != nil:
			f := r.Floor
			s, err := sector(f.Sector)
			if err != nil {
				return err
			}
			t := &floorMove{typ: f.Type, crush: f.Crush, sector: s, direction: f.Direction, newSpecial: f.NewSpecial, texture: f.Tex, dest: f.Dest, speed: f.Speed}
			s.SpecialData = t
			w.addThinker(t)
		case r.Ceiling != nil:
			c := r.Ceiling
			s, err := sector(c.Sector)
			if err != nil {
				return err
			}
			t := &ceiling{typ: c.Type, sector: s, bottom: c.Bottom, top: c.Top, speed: c.Speed, crush: c.Crush, direction: c.Direction, oldDirection: c.OldDirection, tag: c.Tag}
			s.SpecialData = t
			w.addThinker(t)
		case r.Plat != nil:
			pl := r.Plat
			s, err := sector(pl.Sector)
			if err != nil {
				return err
			}
			t := &plat{typ: pl.Type, sector: s, speed: pl.Speed, low: pl.Low, high: pl.High, wait: pl.Wait, count: pl.Count,
				status: pl.Status, oldStatus: pl.OldStatus, crush: pl.Crush, tag: pl.Tag}
			s.SpecialData = t
			w.addThinker(t)
		case r.Light != nil:
			l := r.Light
			s, err := sector(l.Sector)
			if err != nil {
				return err
			}
			switch l.Kind {
			case 0:
				w.addThinker(&fireFlicker{sector: s, count: l.Count, minLight: l.MinLight, maxLight: l.MaxLight})
			case 1:
				w.addThinker(&lightFlash{sector: s, count: l.Count, minLight: l.MinLight, maxLight: l.MaxLight, maxTime: l.A, minTime: l.B})
			case 2:
				w.addThinker(&strobe{sector: s, count: l.Count, minLight: l.MinLight, maxLight: l.MaxLight, darkTime: l.A, brightTime: l.B})
			case 3:
				w.addThinker(&glow{sector: s, minLight: l.MinLight, maxLight: l.MaxLight, direction: l.A})
			default:
				return errors.New("save: unknown light type")
			}
		default:
			return errors.New("save: empty thinker record")
		}
	}
	mobj := func(i int) *Mobj {
		if i <= 0 || i > len(mobjs) {
			return nil
		}
		return mobjs[i-1]
	}
	// second pass: references between mobjs
	n := 0
	for _, r := range b.Thinker {
		if r.Mobj == nil {
			continue
		}
		mo := mobjs[n]
		n++
		mo.Target, mo.Tracer = mobj(r.Mobj.Target), mobj(r.Mobj.Tracer)
	}
	for i, r := range b.Sectors {
		lvl.Sectors[i].SoundTarget = mobj(r.SoundTarget)
	}
	if p.Mo == nil {
		return errors.New("save game has no player")
	}

	pr := b.Player
	p.State, p.ViewZ, p.ViewHeight, p.DeltaViewHeight, p.Bob = pr.State, pr.ViewZ, pr.ViewHeight, pr.DeltaViewHeight, pr.Bob
	p.Health, p.ArmorPoints, p.ArmorType, p.Powers, p.Cards = pr.Health, pr.ArmorPoints, pr.ArmorType, pr.Powers, pr.Cards
	p.Backpack, p.ReadyWeapon, p.PendingWeapon, p.WeaponOwned = pr.Backpack, pr.ReadyWeapon, pr.PendingWeapon, pr.WeaponOwned
	p.Ammo, p.MaxAmmo, p.AttackDown, p.UseDown = pr.Ammo, pr.MaxAmmo, pr.AttackDown, pr.UseDown
	p.Cheats, p.Refire = pr.Cheats, pr.Refire
	p.KillCount, p.ItemCount, p.SecretCount = pr.KillCount, pr.ItemCount, pr.SecretCount
	p.DamageCount, p.BonusCount, p.Attacker = pr.DamageCount, pr.BonusCount, mobj(pr.Attacker)
	p.ExtraLight, p.FixedColormap, p.DidSecret, p.onGround = pr.ExtraLight, pr.FixedColormap, pr.DidSecret, pr.OnGround
	p.Frags = pr.Frags
	for i, ps := range pr.PSprites {
		st, err := stateFor(ps.State)
		if err != nil {
			return err
		}
		p.PSprites[i] = PSprite{State: st, Tics: ps.Tics, SX: ps.SX, SY: ps.SY}
	}

	for _, br := range b.Buttons {
		if br.Line < 0 || br.Line >= len(lvl.Lines) {
			return errors.New("save: bad button line")
		}
		l := &lvl.Lines[br.Line]
		w.buttons = append(w.buttons, &button{line: l, where: br.Where, texture: br.Texture, timer: br.Timer, origin: &l.FrontSector.SoundOrg})
	}
	for _, i := range b.BrainTargets {
		if m := mobj(i); m != nil {
			w.brainTargets = append(w.brainTargets, m)
		}
	}
	w.brainTarget, w.brainEasy = b.BrainTarget, b.BrainEasy
	if len(w.brainTargets) > 0 {
		w.brainTarget %= len(w.brainTargets)
	} else {
		w.brainTarget = 0
	}
	for _, i := range b.BodyQueue {
		if m := mobj(i); m != nil {
			w.bodyQueue = append(w.bodyQueue, m)
		}
	}
	w.scrollLines = w.scrollLines[:0]
	for i := range lvl.Lines {
		if lvl.Lines[i].Special == 48 {
			w.scrollLines = append(w.scrollLines, &lvl.Lines[i])
		}
	}
	return nil
}

func (w *World) SetFastMonsters(fast bool) {
	w.FastMonsters = fast
	w.setFastMonsters(fast)
}
