package game

import . "github.com/tinogoehlert/goom/internal/fixed"

// Hooks notify extensions about tagged things. Extensions may only change
// the world between tics to keep the simulation deterministic.
type Hooks interface {
	// source may be nil.
	MobjKilled(w *World, mo, source *Mobj)
}

func IsMonster(t MobjType) bool {
	info := mobjInfo[t]
	return info.Flags&MFCountKill != 0 || t == MTSkull
}

// CanSpawn reports whether the WADs have sprites for t.
func (w *World) CanSpawn(t MobjType) bool {
	if int(t) < 0 || int(t) >= len(mobjInfo) || mobjInfo[t].Spawn == nil {
		return false
	}
	_, ok := w.Gfx.Sprites[SpriteNames[mobjInfo[t].Spawn.Sprite]]
	return ok
}

// Tagged calls fn for every live tagged thing.
func (w *World) Tagged(fn func(*Mobj)) {
	w.Mobjs(func(mo *Mobj) {
		if mo.Tag != "" && mo.Health > 0 && mo.Flags&MFCorpse == 0 {
			fn(mo)
		}
	})
}

func (w *World) RemoveMapMonsters() {
	var rm []*Mobj
	w.Mobjs(func(mo *Mobj) {
		if mo.Tag == "" && mo.Player == nil && IsMonster(mo.Type) && mo.Flags&MFCorpse == 0 {
			rm = append(rm, mo)
		}
	})
	for _, mo := range rm {
		if mo.Flags&MFCountKill != 0 {
			w.TotalKills--
		}
		w.removeMobj(mo)
	}
}

// SpawnTagged spawns t at a free map spot, preferably out of the player's
// sight. It returns nil if there is no room.
func (w *World) SpawnTagged(t MobjType, tag string) *Mobj {
	spots := w.Level.Things
	if len(spots) == 0 {
		return nil
	}
	var viewer *Mobj
	if w.Player != nil {
		viewer = w.Player.Mo
	}
	// pass 0: hidden and away from the player, pass 1: anywhere free
	for pass := 0; pass < 2; pass++ {
		start := w.Random() * len(spots) / 256
		for n := 0; n < len(spots); n++ {
			mt := &spots[(start+n)%len(spots)]
			x, y := Int(int(mt.X)), Int(int(mt.Y))
			mo := w.SpawnMobj(x, y, OnFloorZ, t)
			if mo.Info.Flags&MFSpawnCeiling != 0 {
				mo.Z = mo.CeilingZ - mo.Height
			}
			ok := w.checkPosition(mo, x, y) && mo.CeilingZ-mo.FloorZ >= mo.Height
			if ok && pass == 0 && viewer != nil {
				near := ApproxDistance(viewer.X-x, viewer.Y-y) < 256*One
				ok = !near && !w.CheckSight(viewer, mo)
			}
			if !ok {
				w.removeMobj(mo)
				continue
			}
			mo.Tag = tag
			mo.Angle = Ang45 * Angle(w.Random()%8)
			mo.ReactionTime = 18
			if mo.Flags&MFCountKill != 0 {
				w.TotalKills++
			}
			fog := w.SpawnMobj(x, y, mo.FloorZ, MTTFog)
			w.startSound(fog, "telept")
			return mo
		}
	}
	return nil
}

// RemoveTagged teleports a tagged thing away.
func (w *World) RemoveTagged(mo *Mobj) {
	if mo.dead {
		return
	}
	fog := w.SpawnMobj(mo.X, mo.Y, mo.Subsector.Sector.FloorHeight, MTTFog)
	w.startSound(fog, "telept")
	if mo.Flags&MFCountKill != 0 && mo.Health > 0 {
		w.TotalKills--
	}
	w.removeMobj(mo)
}

// AimTarget returns the thing under the crosshair. It touches scratch state
// of the playsim, so do not use it in net games.
func (w *World) AimTarget(p *Player) *Mobj {
	if p == nil || p.Mo == nil {
		return nil
	}
	w.aimLineAttack(p.Mo, p.Mo.Angle, 32*64*One)
	return w.mp.lineTarget
}
