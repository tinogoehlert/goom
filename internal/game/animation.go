package game

import . "github.com/tinogoehlert/goom/internal/fixed"

type anim struct {
	texture bool
	base    int
	numPics int
	speed   int
}

var animDefs = []struct {
	texture    bool
	end, start string
}{
	{false, "NUKAGE3", "NUKAGE1"}, {false, "FWATER4", "FWATER1"}, {false, "SWATER4", "SWATER1"},
	{false, "LAVA4", "LAVA1"}, {false, "BLOOD3", "BLOOD1"}, {false, "RROCK08", "RROCK05"},
	{false, "SLIME04", "SLIME01"}, {false, "SLIME08", "SLIME05"}, {false, "SLIME12", "SLIME09"},
	{true, "BLODGR4", "BLODGR1"}, {true, "SLADRIP3", "SLADRIP1"}, {true, "BLODRIP4", "BLODRIP1"},
	{true, "FIREWALL", "FIREWALA"}, {true, "GSTFONT3", "GSTFONT1"}, {true, "FIRELAVA", "FIRELAV3"},
	{true, "FIREMAG3", "FIREMAG1"}, {true, "FIREBLU2", "FIREBLU1"}, {true, "ROCKRED3", "ROCKRED1"},
	{true, "BFALL4", "BFALL1"}, {true, "SFALL4", "SFALL1"}, {true, "WFALL4", "WFALL1"},
	{true, "DBRAIN4", "DBRAIN1"},
}

func (w *World) initAnimations() {
	w.animations = w.animations[:0]
	g := w.Gfx
	for _, d := range animDefs {
		var a anim
		a.texture = d.texture
		a.speed = 8
		if d.texture {
			s, ok1 := g.TextureNum[d.start]
			e, ok2 := g.TextureNum[d.end]
			if !ok1 || !ok2 {
				continue
			}
			a.base, a.numPics = s, e-s+1
		} else {
			s, e := g.FlatNumFor(d.start), g.FlatNumFor(d.end)
			if s < 0 || e < 0 {
				continue
			}
			a.base, a.numPics = s, e-s+1
		}
		if a.numPics < 2 {
			continue
		}
		w.animations = append(w.animations, a)
	}
	// reset translations
	for i := range g.TextureTrans {
		g.TextureTrans[i] = i
	}
	for i := range g.FlatTrans {
		g.FlatTrans[i] = i
	}
}

func (w *World) spawnSpecials() {
	for i := range w.Level.Sectors {
		sec := &w.Level.Sectors[i]
		switch sec.Special {
		case 1:
			f := &lightFlash{sector: sec, maxLight: sec.LightLevel, maxTime: 64, minTime: 7}
			f.minLight = minSurroundingLight(sec, sec.LightLevel)
			f.count = w.Random()&f.maxTime + 1
			sec.Special = 0
			w.addThinker(f)
		case 2:
			w.spawnStrobeFlash(sec, fastDark, false)
		case 3:
			w.spawnStrobeFlash(sec, slowDark, false)
		case 4:
			w.spawnStrobeFlash(sec, fastDark, false)
			sec.Special = 4
		case 8:
			g := &glow{sector: sec, maxLight: sec.LightLevel, direction: -1}
			g.minLight = minSurroundingLight(sec, sec.LightLevel)
			sec.Special = 0
			w.addThinker(g)
		case 9:
			w.TotalSecrets++
		case 10:
			d := &door{sector: sec, typ: doorNormal, direction: 0, speed: doorSpeed, countdown: 30 * TicRate}
			sec.SpecialData = d
			sec.Special = 0
			w.addThinker(d)
		case 12:
			w.spawnStrobeFlash(sec, slowDark, true)
		case 13:
			w.spawnStrobeFlash(sec, fastDark, true)
		case 14:
			d := &door{sector: sec, typ: doorRaiseIn5Mins, direction: 2, speed: doorSpeed,
				topHeight: lowestCeilingSurrounding(sec) - 4*One, topWait: doorWait, countdown: 5 * 60 * TicRate}
			sec.SpecialData = d
			sec.Special = 0
			w.addThinker(d)
		case 17:
			f := &fireFlicker{sector: sec, maxLight: sec.LightLevel, count: 4}
			f.minLight = minSurroundingLight(sec, sec.LightLevel) + 16
			sec.Special = 0
			w.addThinker(f)
		}
	}
	w.scrollLines = w.scrollLines[:0]
	for i := range w.Level.Lines {
		if w.Level.Lines[i].Special == 48 {
			w.scrollLines = append(w.scrollLines, &w.Level.Lines[i])
		}
	}
}

func (w *World) updateSpecials() {
	g := w.Gfx
	for _, a := range w.animations {
		for i := a.base; i < a.base+a.numPics; i++ {
			pic := a.base + (w.LevelTime/a.speed+i)%a.numPics
			if a.texture {
				g.TextureTrans[i] = pic
			} else {
				g.FlatTrans[i] = pic
			}
		}
	}
	for _, l := range w.scrollLines {
		if l.SideNum[0] >= 0 {
			w.Level.Sides[l.SideNum[0]].TextureOffset += One
		}
	}
	n := 0
	for _, b := range w.buttons {
		b.timer--
		if b.timer > 0 {
			w.buttons[n] = b
			n++
			continue
		}
		side := &w.Level.Sides[b.line.SideNum[0]]
		switch b.where {
		case buttonTop:
			side.TopTexture = b.texture
		case buttonMiddle:
			side.MidTexture = b.texture
		case buttonBottom:
			side.BottomTexture = b.texture
		}
		w.startSound(b.origin, "swtchn")
	}
	w.buttons = w.buttons[:n]
}
