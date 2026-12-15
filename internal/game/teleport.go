package game

import . "github.com/tinogoehlert/goom/internal/fixed"

func (w *World) teleport(l *Line, side int, thing *Mobj) bool {
	if thing.Flags&MFMissile != 0 || side == 1 {
		return false
	}
	for _, sec := range w.taggedSectors(l.Tag) {
		var dest *Mobj
		w.Mobjs(func(m *Mobj) {
			if dest == nil && m.Type == MTTeleportMan && m.Subsector.Sector == sec {
				dest = m
			}
		})
		if dest == nil {
			continue
		}
		oldx, oldy, oldz := thing.X, thing.Y, thing.Z
		if !w.teleportMove(thing, dest.X, dest.Y) {
			return false
		}
		thing.Z = thing.FloorZ
		if thing.Player != nil {
			thing.Player.ViewZ = thing.Z + thing.Player.ViewHeight
		}
		fog := w.SpawnMobj(oldx, oldy, oldz, MTTFog)
		w.startSound(fog, "telept")
		fog = w.SpawnMobj(dest.X+20*Cos(dest.Angle), dest.Y+20*Sin(dest.Angle), thing.Z, MTTFog)
		w.startSound(fog, "telept")
		if thing.Player != nil {
			thing.ReactionTime = 18
		}
		thing.Angle = dest.Angle
		thing.MomX, thing.MomY, thing.MomZ = 0, 0, 0
		return true
	}
	return false
}
