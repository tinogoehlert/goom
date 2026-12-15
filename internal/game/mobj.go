package game

import (
	. "github.com/tinogoehlert/goom/internal/fixed"
)

// Mobj is any thing on the map.
type Mobj struct {
	thinkerBase
	X, Y, Z      Fixed
	interp       interpState
	SNext, sprev *Mobj // sector thing list
	bnext, bprev *Mobj // blockmap links
	Angle        Angle
	Sprite       int
	Frame        int
	Subsector    *Subsector
	FloorZ       Fixed
	CeilingZ     Fixed
	Radius       Fixed
	Height       Fixed
	MomX, MomY   Fixed
	MomZ         Fixed
	ValidCount   int
	Type         MobjType
	Info         *MobjInfo
	Tics         int
	State        *State
	Flags        int
	Health       int
	MoveDir      int
	MoveCount    int
	Target       *Mobj
	ReactionTime int
	Threshold    int
	Player       *Player
	LastLook     int
	SpawnPoint   MapThing
	Translation  int    // player color: 0 green, 1 indigo, 2 brown, 3 red
	Tag          string // set by extensions, e.g. the pod a monster stands for
	Tracer       *Mobj
}

func (mo *Mobj) think(w *World) { w.mobjThinker(mo) }

func isNull(s *State) bool { return s == nil || s.Name == "NULL" }

// setMobjState returns false if the mobj was removed.
func (w *World) setMobjState(mo *Mobj, s *State) bool {
	for {
		if isNull(s) {
			mo.State = nil
			w.removeMobj(mo)
			return false
		}
		mo.State = s
		mo.Tics = s.Tics
		mo.Sprite = s.Sprite
		mo.Frame = s.Frame
		if s.Action != nil {
			s.Action(w, mo)
		}
		if mo.dead {
			return false
		}
		s = s.Next
		if mo.Tics != 0 {
			return true
		}
	}
}

func (w *World) explodeMissile(mo *Mobj) {
	mo.MomX, mo.MomY, mo.MomZ = 0, 0, 0
	if !w.setMobjState(mo, mo.Info.Death) {
		return
	}
	mo.Tics -= w.Random() & 3
	if mo.Tics < 1 {
		mo.Tics = 1
	}
	mo.Flags &^= MFMissile
	w.startSound(mo, mo.Info.DeathSound)
}

func (w *World) xyMovement(mo *Mobj) {
	if mo.MomX == 0 && mo.MomY == 0 {
		if mo.Flags&MFSkullFly != 0 {
			mo.Flags &^= MFSkullFly
			mo.MomX, mo.MomY, mo.MomZ = 0, 0, 0
			w.setMobjState(mo, mo.Info.Spawn)
		}
		return
	}
	p := mo.Player
	mo.MomX = max(-MaxMove, min(mo.MomX, MaxMove))
	mo.MomY = max(-MaxMove, min(mo.MomY, MaxMove))
	xmove, ymove := mo.MomX, mo.MomY
	for xmove != 0 || ymove != 0 {
		var px, py Fixed
		if Abs(xmove) > MaxMove/2 || Abs(ymove) > MaxMove/2 {
			px, py = mo.X+xmove/2, mo.Y+ymove/2
			xmove >>= 1
			ymove >>= 1
		} else {
			px, py = mo.X+xmove, mo.Y+ymove
			xmove, ymove = 0, 0
		}
		if !w.tryMove(mo, px, py) {
			switch {
			case p != nil:
				w.slideMove(mo)
			case mo.Flags&MFMissile != 0:
				cl := w.mp.ceilingLine
				if cl != nil && cl.BackSector != nil && cl.BackSector.CeilingPic == w.Gfx.SkyFlat {
					// missiles vanish into the sky
					w.removeMobj(mo)
					return
				}
				w.explodeMissile(mo)
			default:
				mo.MomX, mo.MomY = 0, 0
			}
			if mo.dead {
				return
			}
		}
	}
	if mo.Flags&(MFMissile|MFSkullFly) != 0 {
		return
	}
	if mo.Z > mo.FloorZ {
		return // no friction in the air
	}
	if mo.Flags&MFCorpse != 0 {
		if mo.MomX > One/4 || mo.MomX < -One/4 || mo.MomY > One/4 || mo.MomY < -One/4 {
			if mo.FloorZ != mo.Subsector.Sector.FloorHeight {
				return
			}
		}
	}
	if mo.MomX > -StopSpeed && mo.MomX < StopSpeed && mo.MomY > -StopSpeed && mo.MomY < StopSpeed &&
		(p == nil || (p.Cmd.Forward == 0 && p.Cmd.Side == 0)) {
		if p != nil && mo.State != nil && len(mo.State.Name) == 9 && mo.State.Name[:8] == "PLAY_RUN" {
			w.setMobjState(mo, st("PLAY"))
		}
		mo.MomX, mo.MomY = 0, 0
	} else {
		mo.MomX = Mul(mo.MomX, Friction)
		mo.MomY = Mul(mo.MomY, Friction)
	}
}

func (w *World) zMovement(mo *Mobj) {
	if p := mo.Player; p != nil && mo.Z < mo.FloorZ {
		p.ViewHeight -= mo.FloorZ - mo.Z
		p.DeltaViewHeight = (ViewHeight - p.ViewHeight) >> 3
	}
	mo.Z += mo.MomZ
	if mo.Flags&MFFloat != 0 && mo.Target != nil && mo.Flags&(MFSkullFly|MFInFloat) == 0 {
		dist := ApproxDistance(mo.X-mo.Target.X, mo.Y-mo.Target.Y)
		delta := mo.Target.Z + mo.Height>>1 - mo.Z
		if delta < 0 && dist < -(delta*3) {
			mo.Z -= FloatSpeed
		} else if delta > 0 && dist < delta*3 {
			mo.Z += FloatSpeed
		}
	}
	if mo.Z <= mo.FloorZ {
		if mo.Flags&MFSkullFly != 0 {
			mo.MomZ = -mo.MomZ
		}
		if mo.MomZ < 0 {
			if mo.Player != nil && mo.MomZ < -Gravity*8 {
				mo.Player.DeltaViewHeight = mo.MomZ >> 3
				w.startSound(mo, "oof")
			}
			mo.MomZ = 0
		}
		mo.Z = mo.FloorZ
		if mo.Flags&MFMissile != 0 && mo.Flags&MFNoClip == 0 {
			w.explodeMissile(mo)
			return
		}
	} else if mo.Flags&MFNoGravity == 0 {
		if mo.MomZ == 0 {
			mo.MomZ = -Gravity * 2
		} else {
			mo.MomZ -= Gravity
		}
	}
	if mo.Z+mo.Height > mo.CeilingZ {
		if mo.MomZ > 0 {
			mo.MomZ = 0
		}
		mo.Z = mo.CeilingZ - mo.Height
		if mo.Flags&MFSkullFly != 0 {
			mo.MomZ = -mo.MomZ
		}
		if mo.Flags&MFMissile != 0 && mo.Flags&MFNoClip == 0 {
			w.explodeMissile(mo)
		}
	}
}

func (w *World) nightmareRespawn(mo *Mobj) {
	x := Int(int(mo.SpawnPoint.X))
	y := Int(int(mo.SpawnPoint.Y))
	if !w.checkPosition(mo, x, y) {
		return
	}
	// spawn a teleport fog at the old and new spot
	fog := w.SpawnMobj(mo.X, mo.Y, mo.Subsector.Sector.FloorHeight, MTTFog)
	w.startSound(fog, "telept")
	ss := w.Level.PointInSubsector(x, y)
	fog = w.SpawnMobj(x, y, ss.Sector.FloorHeight, MTTFog)
	w.startSound(fog, "telept")
	z := OnFloorZ
	if mo.Info.Flags&MFSpawnCeiling != 0 {
		z = OnCeilingZ
	}
	n := w.SpawnMobj(x, y, z, mo.Type)
	n.SpawnPoint = mo.SpawnPoint
	n.Angle = Ang45 * Angle(int(mo.SpawnPoint.Angle)/45)
	if mo.SpawnPoint.Options&mtfAmbush != 0 {
		n.Flags |= MFAmbush
	}
	n.ReactionTime = 18
	w.removeMobj(mo)
}

func (w *World) mobjThinker(mo *Mobj) {
	if mo.MomX != 0 || mo.MomY != 0 || mo.Flags&MFSkullFly != 0 {
		w.xyMovement(mo)
		if mo.dead {
			return
		}
	}
	if mo.Z != mo.FloorZ || mo.MomZ != 0 {
		w.zMovement(mo)
		if mo.dead {
			return
		}
	}
	if mo.Tics != -1 {
		mo.Tics--
		if mo.Tics == 0 {
			w.setMobjState(mo, mo.State.Next)
		}
		return
	}
	if mo.Flags&MFCountKill == 0 || !w.RespawnMonsters {
		return
	}
	mo.MoveCount++
	if mo.MoveCount < 12*TicRate || w.LevelTime&31 != 0 || w.Random() > 4 {
		return
	}
	w.nightmareRespawn(mo)
}

func (w *World) SpawnMobj(x, y, z Fixed, t MobjType) *Mobj {
	info := mobjInfo[t]
	mo := &Mobj{
		Type: t, Info: info, X: x, Y: y,
		Radius: info.Radius, Height: info.Height,
		Flags: info.Flags, Health: info.Health,
	}
	if w.Skill != SkillNightmare {
		mo.ReactionTime = info.ReactionTime
	}
	mo.LastLook = w.Random() % 4
	s := info.Spawn
	if s == nil {
		s = st("NULL")
	}
	mo.State = s
	mo.Tics = s.Tics
	mo.Sprite = s.Sprite
	mo.Frame = s.Frame
	w.setThingPosition(mo)
	mo.FloorZ = mo.Subsector.Sector.FloorHeight
	mo.CeilingZ = mo.Subsector.Sector.CeilingHeight
	switch z {
	case OnFloorZ:
		mo.Z = mo.FloorZ
	case OnCeilingZ:
		mo.Z = mo.CeilingZ - info.Height
	default:
		mo.Z = z
	}
	w.addThinker(mo)
	return mo
}

func (w *World) removeMobj(mo *Mobj) {
	if mo.dead {
		return
	}
	w.queueItemRespawn(mo)
	w.unsetThingPosition(mo)
	w.Sound.StopSound(mo)
	mo.remove()
}

const (
	mtfEasy      = 1
	mtfNormal    = 2
	mtfHard      = 4
	mtfAmbush    = 8
	mtfNotSingle = 16
)

func (w *World) spawnPlayer(mt *MapThing) {
	idx := int(mt.Type) - 1
	if idx < 0 || idx >= MaxPlayers || w.Players[idx] == nil {
		return
	}
	p := w.Players[idx]
	if p.State == PlayerReborn {
		p.reborn()
	}
	mo := w.SpawnMobj(Int(int(mt.X)), Int(int(mt.Y)), OnFloorZ, MTPlayer)
	mo.Angle = Ang45 * Angle(int(mt.Angle)/45)
	mo.Player = p
	mo.Translation = idx
	mo.Health = p.Health
	p.Mo = mo
	p.State = PlayerLive
	p.Refire = 0
	p.Message = ""
	p.DamageCount = 0
	p.BonusCount = 0
	p.ExtraLight = 0
	p.FixedColormap = 0
	p.ViewHeight = ViewHeight
	w.setupPsprites(p)
}

func (w *World) spawnMapThing(mt *MapThing) {
	switch {
	case mt.Type == 11:
		w.dmStarts = append(w.dmStarts, *mt)
		return
	case mt.Type >= 1 && mt.Type <= MaxPlayers:
		i := int(mt.Type) - 1
		w.playerStarts[i], w.hasStart[i] = *mt, true
		if w.Deathmatch == 0 {
			w.spawnPlayer(mt)
		}
		return
	}
	if mt.Options&mtfNotSingle != 0 && !w.NetGame {
		return
	}
	var bit int16
	switch {
	case w.Skill <= SkillEasy:
		bit = mtfEasy
	case w.Skill == SkillMedium:
		bit = mtfNormal
	default:
		bit = mtfHard
	}
	if mt.Options&bit == 0 {
		return
	}
	t, ok := edNumIndex[int(mt.Type)]
	if !ok {
		return
	}
	info := mobjInfo[t]
	if w.Deathmatch != 0 && info.Flags&MFNotDMatch != 0 {
		return
	}
	if w.NoMonsters && (t == MTSkull || info.Flags&MFCountKill != 0) {
		return
	}
	z := OnFloorZ
	if info.Flags&MFSpawnCeiling != 0 {
		z = OnCeilingZ
	}
	mo := w.SpawnMobj(Int(int(mt.X)), Int(int(mt.Y)), z, t)
	mo.SpawnPoint = *mt
	if mo.Tics > 0 {
		mo.Tics = 1 + w.Random()%mo.Tics
	}
	if mo.Flags&MFCountKill != 0 {
		w.TotalKills++
	}
	if mo.Flags&MFCountItem != 0 {
		w.TotalItems++
	}
	mo.Angle = Ang45 * Angle(int(mt.Angle)/45)
	if mt.Options&mtfAmbush != 0 {
		mo.Flags |= MFAmbush
	}
}

func (w *World) spawnPuff(x, y, z Fixed) {
	z += Fixed((w.Random() - w.Random()) << 10)
	th := w.SpawnMobj(x, y, z, MTPuff)
	th.MomZ = One
	th.Tics -= w.Random() & 3
	if th.Tics < 1 {
		th.Tics = 1
	}
	if w.mp.attackRange == MeleeRange {
		w.setMobjState(th, st("PUFF3"))
	}
}

func (w *World) spawnBlood(x, y, z Fixed, damage int) {
	z += Fixed((w.Random() - w.Random()) << 10)
	th := w.SpawnMobj(x, y, z, MTBlood)
	th.MomZ = One * 2
	th.Tics -= w.Random() & 3
	if th.Tics < 1 {
		th.Tics = 1
	}
	if damage <= 12 && damage >= 9 {
		w.setMobjState(th, st("BLOOD2"))
	} else if damage < 9 {
		w.setMobjState(th, st("BLOOD3"))
	}
}

func (w *World) checkMissileSpawn(th *Mobj) {
	th.Tics -= w.Random() & 3
	if th.Tics < 1 {
		th.Tics = 1
	}
	th.X += th.MomX >> 1
	th.Y += th.MomY >> 1
	th.Z += th.MomZ >> 1
	if !w.tryMove(th, th.X, th.Y) {
		w.explodeMissile(th)
	}
}

func (w *World) spawnMissile(source, dest *Mobj, t MobjType) *Mobj {
	th := w.SpawnMobj(source.X, source.Y, source.Z+4*8*One, t)
	w.startSound(th, th.Info.SeeSound)
	th.Target = source
	an := PointToAngle2(source.X, source.Y, dest.X, dest.Y)
	if dest.Flags&MFShadow != 0 {
		an += Angle((w.Random() - w.Random()) << 20)
	}
	th.Angle = an
	th.MomX = Mul(th.Info.Speed, Cos(an))
	th.MomY = Mul(th.Info.Speed, Sin(an))
	dist := ApproxDistance(dest.X-source.X, dest.Y-source.Y) / th.Info.Speed
	if dist < 1 {
		dist = 1
	}
	th.MomZ = (dest.Z - source.Z) / dist
	w.checkMissileSpawn(th)
	return th
}

func (w *World) spawnPlayerMissile(source *Mobj, t MobjType) {
	an := source.Angle
	slope := w.aimLineAttack(source, an, 16*64*One)
	if w.mp.lineTarget == nil {
		an += 1 << 26
		slope = w.aimLineAttack(source, an, 16*64*One)
		if w.mp.lineTarget == nil {
			an -= 2 << 26
			slope = w.aimLineAttack(source, an, 16*64*One)
		}
		if w.mp.lineTarget == nil {
			an = source.Angle
			slope = 0
		}
	}
	th := w.SpawnMobj(source.X, source.Y, source.Z+4*8*One, t)
	w.startSound(th, th.Info.SeeSound)
	th.Target = source
	th.Angle = an
	th.MomX = Mul(th.Info.Speed, Cos(an))
	th.MomY = Mul(th.Info.Speed, Sin(an))
	th.MomZ = Mul(th.Info.Speed, slope)
	w.checkMissileSpawn(th)
}
