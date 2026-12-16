package game

import (
	. "github.com/tinogoehlert/goom/internal/fixed"
)

// Movement directions.
const (
	diEast = iota
	diNorthEast
	diNorth
	diNorthWest
	diWest
	diSouthWest
	diSouth
	diSouthEast
	diNoDir
)

var (
	opposite = [9]int{diWest, diSouthWest, diSouth, diSouthEast, diEast, diNorthEast, diNorth, diNorthWest, diNoDir}
	diags    = [4]int{diNorthWest, diNorthEast, diSouthWest, diSouthEast}
	xspeed   = [8]Fixed{One, 47000, 0, -47000, -One, -47000, 0, 47000}
	yspeed   = [8]Fixed{0, 47000, One, 47000, 0, -47000, -One, -47000}
)

func (w *World) recursiveSound(sec *Sector, soundBlocks int, target *Mobj) {
	if sec.ValidCount == w.validCount && sec.SoundTraversed <= soundBlocks+1 {
		return
	}
	sec.ValidCount = w.validCount
	sec.SoundTraversed = soundBlocks + 1
	sec.SoundTarget = target
	for _, ld := range sec.Lines {
		if ld.Flags&MLTwoSided == 0 || ld.BackSector == nil {
			continue
		}
		w.lineOpening(ld)
		if w.mp.openRange <= 0 {
			continue
		}
		other := ld.FrontSector
		if other == sec {
			other = ld.BackSector
		}
		if ld.Flags&MLSoundBlock != 0 {
			if soundBlocks == 0 {
				w.recursiveSound(other, 1, target)
			}
		} else {
			w.recursiveSound(other, soundBlocks, target)
		}
	}
}

func (w *World) noiseAlert(target, emitter *Mobj) {
	w.validCount++
	w.recursiveSound(emitter.Subsector.Sector, 0, target)
}

func (w *World) checkMeleeRange(actor *Mobj) bool {
	pl := actor.Target
	if pl == nil {
		return false
	}
	dist := ApproxDistance(pl.X-actor.X, pl.Y-actor.Y)
	if dist >= MeleeRange-20*One+pl.Info.Radius {
		return false
	}
	return w.CheckSight(actor, pl)
}

func (w *World) checkMissileRange(actor *Mobj) bool {
	if !w.CheckSight(actor, actor.Target) {
		return false
	}
	if actor.Flags&MFJustHit != 0 {
		actor.Flags &^= MFJustHit
		return true
	}
	if actor.ReactionTime != 0 {
		return false
	}
	dist := ApproxDistance(actor.X-actor.Target.X, actor.Y-actor.Target.Y) - 64*One
	if actor.Info.Melee == nil {
		dist -= 128 * One
	}
	d := int(dist >> 16)
	switch actor.Type {
	case MTVile:
		if d > 14*64 {
			return false
		}
	case MTUndead:
		if d < 196 {
			return false
		}
		d >>= 1
	}
	if actor.Type == MTCyborg || actor.Type == MTSpider || actor.Type == MTSkull {
		d >>= 1
	}
	d = min(d, 200)
	if actor.Type == MTCyborg && d > 160 {
		d = 160
	}
	return w.Random() >= d
}

func (w *World) move(actor *Mobj) bool {
	if actor.MoveDir == diNoDir {
		return false
	}
	tryx := actor.X + actor.Info.Speed*xspeed[actor.MoveDir]
	tryy := actor.Y + actor.Info.Speed*yspeed[actor.MoveDir]
	if !w.tryMove(actor, tryx, tryy) {
		m := &w.mp
		if actor.Flags&MFFloat != 0 && m.floatOk {
			if actor.Z < m.tmFloorZ {
				actor.Z += FloatSpeed
			} else {
				actor.Z -= FloatSpeed
			}
			actor.Flags |= MFInFloat
			return true
		}
		if len(m.specHit) == 0 {
			return false
		}
		actor.MoveDir = diNoDir
		good := false
		hits := append([]*Line(nil), m.specHit...)
		for i := len(hits) - 1; i >= 0; i-- {
			if w.useSpecialLine(actor, hits[i], 0) {
				good = true
			}
		}
		return good
	}
	actor.Flags &^= MFInFloat
	if actor.Flags&MFFloat == 0 {
		actor.Z = actor.FloorZ
	}
	return true
}

func (w *World) tryWalk(actor *Mobj) bool {
	if !w.move(actor) {
		return false
	}
	actor.MoveCount = w.Random() & 15
	return true
}

func (w *World) newChaseDir(actor *Mobj) {
	if actor.Target == nil {
		return
	}
	olddir := actor.MoveDir
	turnaround := opposite[olddir]
	dx := actor.Target.X - actor.X
	dy := actor.Target.Y - actor.Y
	var d [3]int
	switch {
	case dx > 10*One:
		d[1] = diEast
	case dx < -10*One:
		d[1] = diWest
	default:
		d[1] = diNoDir
	}
	switch {
	case dy < -10*One:
		d[2] = diSouth
	case dy > 10*One:
		d[2] = diNorth
	default:
		d[2] = diNoDir
	}
	if d[1] != diNoDir && d[2] != diNoDir {
		actor.MoveDir = diags[b2i(dy < 0)<<1+b2i(dx > 0)]
		if actor.MoveDir != turnaround && w.tryWalk(actor) {
			return
		}
	}
	if w.Random() > 200 || Abs(dy) > Abs(dx) {
		d[1], d[2] = d[2], d[1]
	}
	if d[1] == turnaround {
		d[1] = diNoDir
	}
	if d[2] == turnaround {
		d[2] = diNoDir
	}
	for _, dir := range d[1:] {
		if dir != diNoDir {
			actor.MoveDir = dir
			if w.tryWalk(actor) {
				return
			}
		}
	}
	if olddir != diNoDir {
		actor.MoveDir = olddir
		if w.tryWalk(actor) {
			return
		}
	}
	if w.Random()&1 != 0 {
		for dir := diEast; dir <= diSouthEast; dir++ {
			if dir != turnaround {
				actor.MoveDir = dir
				if w.tryWalk(actor) {
					return
				}
			}
		}
	} else {
		for dir := diSouthEast; dir >= diEast; dir-- {
			if dir != turnaround {
				actor.MoveDir = dir
				if w.tryWalk(actor) {
					return
				}
			}
		}
	}
	if turnaround != diNoDir {
		actor.MoveDir = turnaround
		if w.tryWalk(actor) {
			return
		}
	}
	actor.MoveDir = diNoDir
}

// lookForPlayers checks at most two players per call, from LastLook on.
func (w *World) lookForPlayers(actor *Mobj, allAround bool) bool {
	checked := 0
	start := actor.LastLook & (MaxPlayers - 1)
	for n := 0; n < MaxPlayers; n++ {
		i := (start + n) & (MaxPlayers - 1)
		p := w.Players[i]
		if p == nil || p.Mo == nil || p.Health <= 0 {
			continue
		}
		if checked == 2 {
			actor.LastLook = i
			return false
		}
		checked++
		if !w.CheckSight(actor, p.Mo) {
			continue
		}
		if !allAround {
			an := PointToAngle2(actor.X, actor.Y, p.Mo.X, p.Mo.Y) - actor.Angle
			if an > Ang90 && an < Ang270 && ApproxDistance(p.Mo.X-actor.X, p.Mo.Y-actor.Y) > MeleeRange {
				continue
			}
		}
		actor.LastLook = i
		actor.Target = p.Mo
		return true
	}
	return false
}

func faceTarget(w *World, actor *Mobj) {
	if actor.Target == nil {
		return
	}
	actor.Flags &^= MFAmbush
	actor.Angle = PointToAngle2(actor.X, actor.Y, actor.Target.X, actor.Target.Y)
	if actor.Target.Flags&MFShadow != 0 {
		actor.Angle += Angle((w.Random() - w.Random()) << 21)
	}
}

func look(w *World, actor *Mobj) {
	actor.Threshold = 0
	seen := false
	if targ := actor.Subsector.Sector.SoundTarget; targ != nil && targ.Flags&MFShootable != 0 {
		actor.Target = targ
		if actor.Flags&MFAmbush == 0 || w.CheckSight(actor, targ) {
			seen = true
		}
	}
	if !seen && !w.lookForPlayers(actor, false) {
		return
	}
	if s := actor.Info.SeeSound; s != "" {
		switch s {
		case "posit1", "posit2", "posit3":
			s = []string{"posit1", "posit2", "posit3"}[w.Random()%3]
		case "bgsit1", "bgsit2":
			s = []string{"bgsit1", "bgsit2"}[w.Random()%2]
		}
		if actor.Type == MTSpider || actor.Type == MTCyborg {
			w.startSound(nil, s)
		} else {
			w.startSound(actor, s)
		}
	}
	w.setMobjState(actor, actor.Info.See)
}

func chase(w *World, actor *Mobj) {
	if actor.ReactionTime > 0 {
		actor.ReactionTime--
	}
	if actor.Threshold > 0 {
		if actor.Target == nil || actor.Target.Health <= 0 {
			actor.Threshold = 0
		} else {
			actor.Threshold--
		}
	}
	if actor.MoveDir < 8 {
		actor.Angle &= 7 << 29
		delta := int32(actor.Angle - Angle(actor.MoveDir<<29))
		if delta > 0 {
			actor.Angle -= Ang90 / 2
		} else if delta < 0 {
			actor.Angle += Ang90 / 2
		}
	}
	if actor.Target == nil || actor.Target.Flags&MFShootable == 0 {
		if w.lookForPlayers(actor, true) {
			return
		}
		w.setMobjState(actor, actor.Info.Spawn)
		return
	}
	if actor.Flags&MFJustAttacked != 0 {
		actor.Flags &^= MFJustAttacked
		if w.Skill != SkillNightmare && !w.FastMonsters {
			w.newChaseDir(actor)
		}
		return
	}
	if actor.Info.Melee != nil && w.checkMeleeRange(actor) {
		w.startSound(actor, actor.Info.AttackSound)
		w.setMobjState(actor, actor.Info.Melee)
		return
	}
	if actor.Info.Missile != nil {
		if !(w.Skill < SkillNightmare && !w.FastMonsters && actor.MoveCount != 0) && w.checkMissileRange(actor) {
			w.setMobjState(actor, actor.Info.Missile)
			actor.Flags |= MFJustAttacked
			return
		}
	}
	actor.MoveCount--
	if actor.MoveCount < 0 || !w.move(actor) {
		w.newChaseDir(actor)
	}
	if actor.Info.ActiveSound != "" && w.Random() < 3 {
		w.startSound(actor, actor.Info.ActiveSound)
	}
}

func hitscan(w *World, actor *Mobj, sound string, shots int) {
	if actor.Target == nil {
		return
	}
	w.startSound(actor, sound)
	faceTarget(w, actor)
	bangle := actor.Angle
	slope := w.aimLineAttack(actor, bangle, MissileRange)
	for range shots {
		angle := bangle + Angle((w.Random()-w.Random())<<20)
		damage := (w.Random()%5 + 1) * 3
		w.lineAttack(actor, angle, MissileRange, slope, damage)
	}
}

func melee(w *World, actor *Mobj, sound string, damage int) bool {
	if !w.checkMeleeRange(actor) {
		return false
	}
	w.startSound(actor, sound)
	w.DamageMobj(actor.Target, actor, actor, damage)
	return true
}

func setMissileMom(mo *Mobj) {
	mo.MomX = Mul(mo.Info.Speed, Cos(mo.Angle))
	mo.MomY = Mul(mo.Info.Speed, Sin(mo.Angle))
}

const fatSpread = Ang90 / 8

func (w *World) painShootSkull(actor *Mobj, angle Angle) {
	count := 0
	w.Mobjs(func(mo *Mobj) {
		if mo.Type == MTSkull {
			count++
		}
	})
	if count > 20 {
		return
	}
	prestep := 4*One + 3*(actor.Info.Radius+mobjInfo[MTSkull].Radius)/2
	x := actor.X + Mul(prestep, Cos(angle))
	y := actor.Y + Mul(prestep, Sin(angle))
	n := w.SpawnMobj(x, y, actor.Z+8*One, MTSkull)
	if !w.tryMove(n, n.X, n.Y) {
		w.DamageMobj(n, actor, actor, 10000)
		return
	}
	n.Target = actor.Target
	skullAttack(w, n)
}

func skullAttack(w *World, actor *Mobj) {
	dest := actor.Target
	if dest == nil {
		return
	}
	const skullSpeed = 20 * One
	actor.Flags |= MFSkullFly
	w.startSound(actor, actor.Info.AttackSound)
	faceTarget(w, actor)
	actor.MomX = Mul(skullSpeed, Cos(actor.Angle))
	actor.MomY = Mul(skullSpeed, Sin(actor.Angle))
	dist := ApproxDistance(dest.X-actor.X, dest.Y-actor.Y) / skullSpeed
	if dist < 1 {
		dist = 1
	}
	actor.MomZ = (dest.Z + dest.Height>>1 - actor.Z) / dist
}

func fall(w *World, actor *Mobj) { actor.Flags &^= MFSolid }

func (w *World) vileFire(actor *Mobj) {
	dest := actor.Tracer
	if dest == nil || actor.Target == nil {
		return
	}
	if !w.CheckSight(actor.Target, dest) {
		return
	}
	w.unsetThingPosition(actor)
	actor.X = dest.X + Mul(24*One, Cos(dest.Angle))
	actor.Y = dest.Y + Mul(24*One, Sin(dest.Angle))
	actor.Z = dest.Z
	w.setThingPosition(actor)
}

func (w *World) vileChase(actor *Mobj) {
	if actor.MoveDir != diNoDir {
		tryx := actor.X + actor.Info.Speed*xspeed[actor.MoveDir]
		tryy := actor.Y + actor.Info.Speed*yspeed[actor.MoveDir]
		l := w.Level
		xl := int((tryx - l.BmapOrgX - MaxRadius*2) >> mapBlockShift)
		xh := int((tryx - l.BmapOrgX + MaxRadius*2) >> mapBlockShift)
		yl := int((tryy - l.BmapOrgY - MaxRadius*2) >> mapBlockShift)
		yh := int((tryy - l.BmapOrgY + MaxRadius*2) >> mapBlockShift)
		var corpse *Mobj
		check := func(th *Mobj) bool {
			if th.Flags&MFCorpse == 0 || th.Tics != -1 || th.Info.Raise == nil {
				return true
			}
			maxdist := th.Info.Radius + mobjInfo[MTVile].Radius
			if Abs(th.X-tryx) > maxdist || Abs(th.Y-tryy) > maxdist {
				return true
			}
			th.MomX, th.MomY = 0, 0
			th.Height <<= 2
			ok := w.checkPosition(th, th.X, th.Y)
			th.Height >>= 2
			if !ok {
				return true
			}
			corpse = th
			return false
		}
		for bx := xl; bx <= xh; bx++ {
			for by := yl; by <= yh; by++ {
				if w.blockThingsIterator(bx, by, check) {
					continue
				}
				temp := actor.Target
				actor.Target = corpse
				faceTarget(w, actor)
				actor.Target = temp
				w.setMobjState(actor, st("VILE_HEAL1"))
				w.startSound(corpse, "slop")
				info := corpse.Info
				w.setMobjState(corpse, info.Raise)
				corpse.Height <<= 2
				corpse.Flags = info.Flags
				corpse.Health = info.Health
				corpse.Target = nil
				return
			}
		}
	}
	chase(w, actor)
}

func (w *World) bossDeath(mo *Mobj) {
	if w.NoBossActions {
		return
	}
	if w.Mode == Commercial {
		if w.Map != 7 || (mo.Type != MTFatso && mo.Type != MTBaby) {
			return
		}
	} else {
		switch w.Episode {
		case 1:
			if w.Map != 8 || mo.Type != MTBruiser {
				return
			}
		case 2:
			if w.Map != 8 || mo.Type != MTCyborg {
				return
			}
		case 3:
			if w.Map != 8 || mo.Type != MTSpider {
				return
			}
		case 4:
			switch w.Map {
			case 6:
				if mo.Type != MTCyborg {
					return
				}
			case 8:
				if mo.Type != MTSpider {
					return
				}
			default:
				return
			}
		default:
			if w.Map != 8 {
				return
			}
		}
	}
	anyAlive := false
	for _, p := range w.Players {
		if p != nil && p.Health > 0 {
			anyAlive = true
		}
	}
	if !anyAlive {
		return
	}
	alive := false
	w.Mobjs(func(o *Mobj) {
		if o != mo && o.Type == mo.Type && o.Health > 0 {
			alive = true
		}
	})
	if alive {
		return
	}
	if w.Mode == Commercial {
		if w.Map == 7 {
			if mo.Type == MTFatso {
				w.doFloorTag(666, floorLowerToLowest)
				return
			}
			if mo.Type == MTBaby {
				w.doFloorTag(667, floorRaiseToTexture)
				return
			}
		}
	} else {
		switch w.Episode {
		case 1:
			w.doFloorTag(666, floorLowerToLowest)
			return
		case 4:
			switch w.Map {
			case 6:
				w.doDoorTag(666, doorBlazeOpen)
				return
			case 8:
				w.doFloorTag(666, floorLowerToLowest)
				return
			}
		}
	}
	w.ExitLevel = true
}

func brainExplosion(w *World, x, y Fixed) {
	z := Fixed(128 + w.Random()*2*int(One))
	th := w.SpawnMobj(x, y, z, MTRocket)
	th.MomZ = Fixed(w.Random() * 512)
	w.setMobjState(th, st("BRAINEXPLODE1"))
	th.Tics -= w.Random() & 7
	if th.Tics < 1 {
		th.Tics = 1
	}
}

var mobjActions = map[string]ActionFunc{
	"Look":       look,
	"Chase":      chase,
	"FaceTarget": faceTarget,
	"Pain":       func(w *World, a *Mobj) { w.startSound(a, a.Info.PainSound) },
	"Fall":       fall,
	"XScream":    func(w *World, a *Mobj) { w.startSound(a, "slop") },
	"Explode":    func(w *World, a *Mobj) { w.radiusAttack(a, a.Target, 128) },
	"Scream": func(w *World, a *Mobj) {
		s := a.Info.DeathSound
		switch s {
		case "":
			return
		case "podth1", "podth2", "podth3":
			s = []string{"podth1", "podth2", "podth3"}[w.Random()%3]
		case "bgdth1", "bgdth2":
			s = []string{"bgdth1", "bgdth2"}[w.Random()%2]
		}
		if a.Type == MTSpider || a.Type == MTCyborg {
			w.startSound(nil, s)
		} else {
			w.startSound(a, s)
		}
	},
	"PlayerScream": func(w *World, a *Mobj) {
		s := "pldeth"
		if w.Mode == Commercial && a.Health < -50 {
			s = "pdiehi"
		}
		w.startSound(a, s)
	},
	"PosAttack":  func(w *World, a *Mobj) { hitscan(w, a, "pistol", 1) },
	"SPosAttack": func(w *World, a *Mobj) { hitscan(w, a, "shotgn", 3) },
	"CPosAttack": func(w *World, a *Mobj) { hitscan(w, a, "shotgn", 1) },
	"CPosRefire": func(w *World, a *Mobj) {
		faceTarget(w, a)
		if w.Random() < 40 {
			return
		}
		if a.Target == nil || a.Target.Health <= 0 || !w.CheckSight(a, a.Target) {
			w.setMobjState(a, a.Info.See)
		}
	},
	"SpidRefire": func(w *World, a *Mobj) {
		faceTarget(w, a)
		if w.Random() < 10 {
			return
		}
		if a.Target == nil || a.Target.Health <= 0 || !w.CheckSight(a, a.Target) {
			w.setMobjState(a, a.Info.See)
		}
	},
	"BspiAttack": func(w *World, a *Mobj) {
		if a.Target != nil {
			faceTarget(w, a)
			w.spawnMissile(a, a.Target, MTArachPlaz)
		}
	},
	"TroopAttack": func(w *World, a *Mobj) {
		if a.Target == nil {
			return
		}
		faceTarget(w, a)
		if !melee(w, a, "claw", (w.Random()%8+1)*3) {
			w.spawnMissile(a, a.Target, MTTroopShot)
		}
	},
	"SargAttack": func(w *World, a *Mobj) {
		if a.Target == nil {
			return
		}
		faceTarget(w, a)
		melee(w, a, "", (w.Random()%10+1)*4)
	},
	"HeadAttack": func(w *World, a *Mobj) {
		if a.Target == nil {
			return
		}
		faceTarget(w, a)
		if !melee(w, a, "", (w.Random()%6+1)*10) {
			w.spawnMissile(a, a.Target, MTHeadShot)
		}
	},
	"CyberAttack": func(w *World, a *Mobj) {
		if a.Target != nil {
			faceTarget(w, a)
			w.spawnMissile(a, a.Target, MTRocket)
		}
	},
	"BruisAttack": func(w *World, a *Mobj) {
		if a.Target == nil {
			return
		}
		if !melee(w, a, "claw", (w.Random()%8+1)*10) {
			w.spawnMissile(a, a.Target, MTBruiserShot)
		}
	},
	"SkelMissile": func(w *World, a *Mobj) {
		if a.Target == nil {
			return
		}
		faceTarget(w, a)
		a.Z += 16 * One
		mo := w.spawnMissile(a, a.Target, MTTracer)
		a.Z -= 16 * One
		mo.X += mo.MomX
		mo.Y += mo.MomY
		mo.Tracer = a.Target
	},
	"Tracer": func(w *World, a *Mobj) {
		if w.LevelTime&3 != 0 {
			return
		}
		w.spawnPuff(a.X, a.Y, a.Z)
		th := w.SpawnMobj(a.X-a.MomX, a.Y-a.MomY, a.Z, MTSmoke)
		th.MomZ = One
		th.Tics -= w.Random() & 3
		if th.Tics < 1 {
			th.Tics = 1
		}
		dest := a.Tracer
		if dest == nil || dest.Health <= 0 {
			return
		}
		const traceAngle = 0xc000000
		exact := PointToAngle2(a.X, a.Y, dest.X, dest.Y)
		if exact != a.Angle {
			if exact-a.Angle > 0x80000000 {
				a.Angle -= traceAngle
				if exact-a.Angle < 0x80000000 {
					a.Angle = exact
				}
			} else {
				a.Angle += traceAngle
				if exact-a.Angle > 0x80000000 {
					a.Angle = exact
				}
			}
		}
		setMissileMom(a)
		dist := ApproxDistance(dest.X-a.X, dest.Y-a.Y) / a.Info.Speed
		if dist < 1 {
			dist = 1
		}
		slope := (dest.Z + 40*One - a.Z) / dist
		if slope < a.MomZ {
			a.MomZ -= One / 8
		} else {
			a.MomZ += One / 8
		}
	},
	"SkelWhoosh": func(w *World, a *Mobj) {
		if a.Target != nil {
			faceTarget(w, a)
			w.startSound(a, "skeswg")
		}
	},
	"SkelFist": func(w *World, a *Mobj) {
		if a.Target == nil {
			return
		}
		faceTarget(w, a)
		melee(w, a, "skepch", (w.Random()%10+1)*6)
	},
	"VileChase":   func(w *World, a *Mobj) { w.vileChase(a) },
	"VileStart":   func(w *World, a *Mobj) { w.startSound(a, "vilatk") },
	"StartFire":   func(w *World, a *Mobj) { w.startSound(a, "flamst"); w.vileFire(a) },
	"FireCrackle": func(w *World, a *Mobj) { w.startSound(a, "flame"); w.vileFire(a) },
	"Fire":        func(w *World, a *Mobj) { w.vileFire(a) },
	"VileTarget": func(w *World, a *Mobj) {
		if a.Target == nil {
			return
		}
		faceTarget(w, a)
		fog := w.SpawnMobj(a.Target.X, a.Target.Y, a.Target.Z, MTFire)
		a.Tracer = fog
		fog.Target = a
		fog.Tracer = a.Target
		w.vileFire(fog)
	},
	"VileAttack": func(w *World, a *Mobj) {
		if a.Target == nil {
			return
		}
		faceTarget(w, a)
		if !w.CheckSight(a, a.Target) {
			return
		}
		w.startSound(a, "barexp")
		w.DamageMobj(a.Target, a, a, 20)
		a.Target.MomZ = Fixed(1000 * int(One) / a.Target.Info.Mass)
		fire := a.Tracer
		if fire == nil {
			return
		}
		fire.X = a.Target.X - Mul(24*One, Cos(a.Angle))
		fire.Y = a.Target.Y - Mul(24*One, Sin(a.Angle))
		w.radiusAttack(fire, a, 70)
	},
	"FatRaise": func(w *World, a *Mobj) { faceTarget(w, a); w.startSound(a, "manatk") },
	"FatAttack1": func(w *World, a *Mobj) {
		if a.Target == nil {
			return
		}
		faceTarget(w, a)
		a.Angle += fatSpread
		w.spawnMissile(a, a.Target, MTFatShot)
		mo := w.spawnMissile(a, a.Target, MTFatShot)
		mo.Angle += fatSpread
		setMissileMom(mo)
	},
	"FatAttack2": func(w *World, a *Mobj) {
		if a.Target == nil {
			return
		}
		faceTarget(w, a)
		a.Angle -= fatSpread
		w.spawnMissile(a, a.Target, MTFatShot)
		mo := w.spawnMissile(a, a.Target, MTFatShot)
		mo.Angle -= fatSpread * 2
		setMissileMom(mo)
	},
	"FatAttack3": func(w *World, a *Mobj) {
		if a.Target == nil {
			return
		}
		faceTarget(w, a)
		mo := w.spawnMissile(a, a.Target, MTFatShot)
		mo.Angle -= fatSpread / 2
		setMissileMom(mo)
		mo = w.spawnMissile(a, a.Target, MTFatShot)
		mo.Angle += fatSpread / 2
		setMissileMom(mo)
	},
	"SkullAttack": skullAttack,
	"PainAttack": func(w *World, a *Mobj) {
		if a.Target != nil {
			faceTarget(w, a)
			w.painShootSkull(a, a.Angle)
		}
	},
	"PainDie": func(w *World, a *Mobj) {
		fall(w, a)
		w.painShootSkull(a, a.Angle+Ang90)
		w.painShootSkull(a, a.Angle+Ang180)
		w.painShootSkull(a, a.Angle+Ang270)
	},
	"BossDeath": func(w *World, a *Mobj) { w.bossDeath(a) },
	"Hoof":      func(w *World, a *Mobj) { w.startSound(a, "hoof"); chase(w, a) },
	"Metal":     func(w *World, a *Mobj) { w.startSound(a, "metal"); chase(w, a) },
	"BabyMetal": func(w *World, a *Mobj) { w.startSound(a, "bspwlk"); chase(w, a) },
	"KeenDie": func(w *World, a *Mobj) {
		fall(w, a)
		alive := false
		w.Mobjs(func(o *Mobj) {
			if o != a && o.Type == a.Type && o.Health > 0 {
				alive = true
			}
		})
		if !alive {
			w.doDoorTag(666, doorOpen)
		}
	},
	"BrainAwake": func(w *World, a *Mobj) {
		w.brainTargets = w.brainTargets[:0]
		w.Mobjs(func(o *Mobj) {
			if o.Type == MTBossTarget {
				w.brainTargets = append(w.brainTargets, o)
			}
		})
		w.brainTarget = 0
		w.startSound(nil, "bossit")
	},
	"BrainPain": func(w *World, a *Mobj) { w.startSound(nil, "bospn") },
	"BrainScream": func(w *World, a *Mobj) {
		for x := a.X - 196*One; x < a.X+320*One; x += One * 8 {
			brainExplosion(w, x, a.Y-320*One)
		}
		w.startSound(nil, "bosdth")
	},
	"BrainExplode": func(w *World, a *Mobj) {
		brainExplosion(w, a.X+Fixed((w.Random()-w.Random())*2048), a.Y)
	},
	"BrainDie": func(w *World, a *Mobj) { w.ExitLevel = true },
	"BrainSpit": func(w *World, a *Mobj) {
		w.brainEasy = !w.brainEasy
		if w.Skill <= SkillEasy && !w.brainEasy {
			return
		}
		if len(w.brainTargets) == 0 {
			return
		}
		targ := w.brainTargets[w.brainTarget]
		w.brainTarget = (w.brainTarget + 1) % len(w.brainTargets)
		n := w.spawnMissile(a, targ, MTSpawnShot)
		n.Target = targ
		if n.MomY != 0 && n.State.Tics > 0 {
			n.ReactionTime = int((targ.Y-a.Y)/n.MomY) / n.State.Tics
		}
		w.startSound(nil, "bospit")
	},
	"SpawnSound": func(w *World, a *Mobj) { w.startSound(a, "boscub"); spawnFly(w, a) },
	"SpawnFly":   spawnFly,
	"BFGSpray":   bfgSpray,
}

func spawnFly(w *World, mo *Mobj) {
	mo.ReactionTime--
	if mo.ReactionTime > 0 {
		return
	}
	targ := mo.Target
	if targ == nil {
		w.removeMobj(mo)
		return
	}
	fog := w.SpawnMobj(targ.X, targ.Y, targ.Z, MTSpawnFire)
	w.startSound(fog, "telept")
	r := w.Random()
	var t MobjType
	switch {
	case r < 50:
		t = MTTroop
	case r < 90:
		t = MTSergeant
	case r < 120:
		t = MTShadows
	case r < 130:
		t = MTPain
	case r < 160:
		t = MTHead
	case r < 162:
		t = MTVile
	case r < 172:
		t = MTUndead
	case r < 192:
		t = MTBaby
	case r < 222:
		t = MTFatso
	case r < 246:
		t = MTKnight
	default:
		t = MTBruiser
	}
	n := w.SpawnMobj(targ.X, targ.Y, targ.Z, t)
	if w.lookForPlayers(n, true) {
		w.setMobjState(n, n.Info.See)
	}
	w.teleportMove(n, n.X, n.Y)
	w.removeMobj(mo)
}
