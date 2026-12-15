package game

import . "github.com/tinogoehlert/goom/internal/fixed"

const (
	bodyQueueSize   = 32
	itemRespawnTics = 30 * TicRate
)

type itemRespawn struct {
	spot MapThing
	time int
}

func (w *World) checkSpot(player int, mt *MapThing) bool {
	x, y := Int(int(mt.X)), Int(int(mt.Y))
	for i, p := range w.Players {
		if i == player || p == nil || p.Mo == nil {
			continue
		}
		if Abs(p.Mo.X-x) < 2*p.Mo.Radius && Abs(p.Mo.Y-y) < 2*p.Mo.Radius {
			return false
		}
	}
	return true
}

func (w *World) spawnPlayerAt(i int, mt MapThing, fog bool) {
	mt.Type = int16(i + 1)
	w.spawnPlayer(&mt)
	if fog {
		an := Ang45 * Angle(int(mt.Angle)/45)
		x := Int(int(mt.X)) + 20*Cos(an)
		y := Int(int(mt.Y)) + 20*Sin(an)
		ss := w.Level.PointInSubsector(x, y)
		f := w.SpawnMobj(x, y, ss.Sector.FloorHeight, MTTFog)
		w.startSound(f, "telept")
	}
}

func (w *World) dmSpawnPlayer(i int) {
	if len(w.dmStarts) == 0 {
		w.respawnSomewhere(i)
		return
	}
	for tries := 0; tries < 20; tries++ {
		mt := w.dmStarts[w.Random()%len(w.dmStarts)]
		if w.checkSpot(i, &mt) {
			w.spawnPlayerAt(i, mt, w.LevelTime > 0)
			return
		}
	}
	w.spawnPlayerAt(i, w.dmStarts[0], w.LevelTime > 0)
}

// respawnSomewhere prefers the player's own start, then any free one.
func (w *World) respawnSomewhere(i int) {
	fog := w.LevelTime > 0
	if w.hasStart[i] && w.checkSpot(i, &w.playerStarts[i]) {
		w.spawnPlayerAt(i, w.playerStarts[i], fog)
		return
	}
	for j := range w.playerStarts {
		if w.hasStart[j] && w.checkSpot(i, &w.playerStarts[j]) {
			w.spawnPlayerAt(i, w.playerStarts[j], fog)
			return
		}
	}
	for j := range w.playerStarts {
		if w.hasStart[j] {
			w.spawnPlayerAt(i, w.playerStarts[j], fog)
			return
		}
	}
}

func (w *World) rebornPlayer(i int) {
	p := w.Players[i]
	if p.Mo != nil {
		p.Mo.Player = nil
		w.queueBody(p.Mo)
	}
	p.Mo = nil
	if w.Deathmatch != 0 {
		w.dmSpawnPlayer(i)
	} else {
		w.respawnSomewhere(i)
	}
}

func (w *World) queueBody(mo *Mobj) {
	w.bodyQueue = append(w.bodyQueue, mo)
	if len(w.bodyQueue) > bodyQueueSize {
		w.removeMobj(w.bodyQueue[0])
		w.bodyQueue = w.bodyQueue[1:]
	}
}

func (w *World) PlayerLeft(i int) {
	p := w.Players[i]
	if p == nil || p == w.Player {
		return
	}
	if p.Mo != nil {
		w.removeMobj(p.Mo)
	}
	w.Players[i] = nil
}

func (w *World) queueItemRespawn(mo *Mobj) {
	if w.Deathmatch != 2 || mo.Flags&MFSpecial == 0 || mo.Flags&MFDropped != 0 {
		return
	}
	switch mo.Type {
	case TypeByName("INVULNERABILITY"), TypeByName("INVISIBILITY"):
		return // invulnerability and invisibility never return
	}
	w.itemQueue = append(w.itemQueue, itemRespawn{spot: mo.SpawnPoint, time: w.LevelTime})
}

func (w *World) respawnItems() {
	if len(w.itemQueue) == 0 || w.LevelTime-w.itemQueue[0].time < itemRespawnTics {
		return
	}
	it := w.itemQueue[0]
	w.itemQueue = w.itemQueue[1:]
	x, y := Int(int(it.spot.X)), Int(int(it.spot.Y))
	ss := w.Level.PointInSubsector(x, y)
	f := w.SpawnMobj(x, y, ss.Sector.FloorHeight, MTIFog)
	w.startSound(f, "itmbk")
	t, ok := edNumIndex[int(it.spot.Type)]
	if !ok {
		return
	}
	z := OnFloorZ
	if mobjInfo[t].Flags&MFSpawnCeiling != 0 {
		z = OnCeilingZ
	}
	mo := w.SpawnMobj(x, y, z, t)
	mo.SpawnPoint = it.spot
	mo.Angle = Ang45 * Angle(int(it.spot.Angle)/45)
}

func PlayerName(i int) string {
	return [MaxPlayers]string{"Green", "Indigo", "Brown", "Red"}[i]
}

// TotalFrags is kills of others minus suicides.
func (p *Player) TotalFrags() int {
	n := 0
	for i, f := range p.Frags {
		if i == p.Num {
			n -= f
		} else {
			n += f
		}
	}
	return n
}

// Checksum hashes the state that diverges first on a desync.
func (w *World) Checksum() uint32 {
	h := uint32(2166136261)
	mix := func(v int64) {
		for i := 0; i < 8; i++ {
			h ^= uint32(v & 0xff)
			h *= 16777619
			v >>= 8
		}
	}
	mix(int64(w.LevelTime))
	mix(int64(w.rndIndex))
	for _, p := range w.Players {
		if p == nil || p.Mo == nil {
			mix(-1)
			continue
		}
		mix(int64(p.Mo.X))
		mix(int64(p.Mo.Y))
		mix(int64(p.Mo.Z))
		mix(int64(p.Mo.Angle))
		mix(int64(p.Health))
	}
	w.Mobjs(func(mo *Mobj) {
		mix(int64(mo.X) ^ int64(mo.Y)<<1)
		mix(int64(mo.Health))
	})
	return h
}
