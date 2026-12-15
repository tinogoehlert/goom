package game

type fireFlicker struct {
	thinkerBase
	sector             *Sector
	count              int
	maxLight, minLight int
}

func (f *fireFlicker) think(w *World) {
	f.count--
	if f.count > 0 {
		return
	}
	amount := (w.Random() & 3) * 16
	if f.sector.LightLevel-amount < f.minLight {
		f.sector.LightLevel = f.minLight
	} else {
		f.sector.LightLevel = f.maxLight - amount
	}
	f.count = 4
}

type lightFlash struct {
	thinkerBase
	sector             *Sector
	count              int
	maxLight, minLight int
	maxTime, minTime   int
}

func (f *lightFlash) think(w *World) {
	f.count--
	if f.count > 0 {
		return
	}
	if f.sector.LightLevel == f.maxLight {
		f.sector.LightLevel = f.minLight
		f.count = w.Random()&f.minTime + 1
	} else {
		f.sector.LightLevel = f.maxLight
		f.count = w.Random()&f.maxTime + 1
	}
}

type strobe struct {
	thinkerBase
	sector               *Sector
	count                int
	minLight, maxLight   int
	darkTime, brightTime int
}

func (s *strobe) think(w *World) {
	s.count--
	if s.count > 0 {
		return
	}
	if s.sector.LightLevel == s.minLight {
		s.sector.LightLevel = s.maxLight
		s.count = s.brightTime
	} else {
		s.sector.LightLevel = s.minLight
		s.count = s.darkTime
	}
}

type glow struct {
	thinkerBase
	sector             *Sector
	minLight, maxLight int
	direction          int
}

func (g *glow) think(w *World) {
	const glowSpeed = 8
	s := g.sector
	if g.direction == -1 {
		s.LightLevel -= glowSpeed
		if s.LightLevel <= g.minLight {
			s.LightLevel += glowSpeed
			g.direction = 1
		}
	} else {
		s.LightLevel += glowSpeed
		if s.LightLevel >= g.maxLight {
			s.LightLevel -= glowSpeed
			g.direction = -1
		}
	}
}

const (
	strobeBright = 5
	fastDark     = 15
	slowDark     = 35
)

func (w *World) spawnStrobeFlash(sec *Sector, darkTime int, inSync bool) {
	s := &strobe{sector: sec, darkTime: darkTime, brightTime: strobeBright, maxLight: sec.LightLevel}
	s.minLight = minSurroundingLight(sec, sec.LightLevel)
	if s.minLight == s.maxLight {
		s.minLight = 0
	}
	sec.Special = 0
	if inSync {
		s.count = 1
	} else {
		s.count = w.Random()&7 + 1
	}
	w.addThinker(s)
}

func (w *World) lightTurnOn(l *Line, bright int) {
	for _, sec := range w.taggedSectors(l.Tag) {
		if bright == 0 {
			for _, ln := range sec.Lines {
				if o := nextSector(ln, sec); o != nil && o.LightLevel > bright {
					bright = o.LightLevel
				}
			}
		}
		sec.LightLevel = bright
	}
}

func (w *World) turnTagLightsOff(l *Line) {
	for _, sec := range w.taggedSectors(l.Tag) {
		m := sec.LightLevel
		for _, ln := range sec.Lines {
			if o := nextSector(ln, sec); o != nil && o.LightLevel < m {
				m = o.LightLevel
			}
		}
		sec.LightLevel = m
	}
}
