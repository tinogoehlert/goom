package doom

import (
	"strings"

	"github.com/tinogoehlert/goom/internal/game"
)

// Own story texts, not the original prose.
var episodeTexts = [4]string{
	"The base on Phobos is quiet at last.\n" +
		"The guardians of the anomaly lie\n" +
		"broken at your feet.\n\n" +
		"But the gate did not lead home.\n" +
		"It led to Deimos, and Deimos is\n" +
		"no longer where it should be.\n\n" +
		"Something is waiting there.\n" +
		"You reload and step through.",
	"The tower falls silent beneath you.\n" +
		"From its edge you see the truth:\n" +
		"Deimos floats above Hell itself.\n\n" +
		"There is only one way left to go,\n" +
		"and it is down.\n\n" +
		"You take the long way.",
	"The great spider is dead and the\n" +
		"stench of its defeat fills the air.\n\n" +
		"A hidden door opens onto a road\n" +
		"that leads back to Earth.\n\n" +
		"You have earned the walk home.\n" +
		"Earth, however, has not been spared.",
	"The beast that tore through the\n" +
		"homeworld is no more.\n\n" +
		"The war is not finished, but for\n" +
		"tonight the dead stay dead.\n\n" +
		"Rest. They will be back.",
}

var doom2Texts = map[int]string{
	6: "The first stretch of the starport\n" +
		"is behind you, scorched and silent.\n\n" +
		"The machinery here still hums,\n" +
		"and the way deeper lies open.\n\n" +
		"Keep moving.",
	11: "The starport hub is clear.\n\n" +
		"Its transmitter now carries every\n" +
		"remaining survivor off the planet.\n\n" +
		"You are the only one still here,\n" +
		"and the invasion's source lies\n" +
		"somewhere inside the city.",
	20: "You have fought through the city,\n" +
		"block by burning block.\n\n" +
		"Now you know where the gate is,\n" +
		"and you know it is on the other side.\n\n" +
		"Into the fire.",
	30: "The creature at the heart of the\n" +
		"invasion collapses in on itself.\n\n" +
		"The ground stops shaking.\n" +
		"The sky clears.\n\n" +
		"Earth will be rebuilt, and you\n" +
		"will be there to see it.",
	15: "You find a passage nobody was\n" +
		"meant to find.\n\n" +
		"Beyond it lies something older\n" +
		"and stranger than the rest.",
	31: "Deeper still.\n\n" +
		"Whatever built this place did not\n" +
		"expect visitors.",
}

var episodeFlats = [4]string{"FLOOR4_8", "SFLR6_1", "MFLR8_4", "MFLR8_3"}

type finale struct {
	v       *video
	snd     *sounds
	mode    game.GameMode
	text    string
	flat    string
	picture string
	count   int
	stage   int // 0 text, 1 picture
	endGame bool
}

func newFinale(v *video, snd *sounds, mode game.GameMode, episode, mapNum int) *finale {
	f := &finale{v: v, snd: snd, mode: mode}
	if mode == game.Commercial {
		f.text = doom2Texts[mapNum]
		switch mapNum {
		case 6:
			f.flat = "SLIME16"
		case 11:
			f.flat = "RROCK14"
		case 20:
			f.flat = "RROCK07"
		case 30:
			f.flat = "RROCK17"
			f.picture = "BOSSBACK"
			f.endGame = true
		case 15:
			f.flat = "RROCK13"
		case 31:
			f.flat = "RROCK19"
		}
		snd.playMusic("read_m", true)
		return f
	}
	e := min(max(episode, 1), 4) - 1
	f.text = episodeTexts[e]
	f.flat = episodeFlats[e]
	f.endGame = true
	switch e {
	case 0:
		f.picture = "HELP2"
		if mode == game.Retail {
			f.picture = "CREDIT"
		}
	case 1:
		f.picture = "VICTORY2"
	case 2:
		f.picture = "PFUB2"
	case 3:
		f.picture = "ENDPIC"
	}
	snd.playMusic("victor", true)
	return f
}

// mapFinale is the story text and end picture UMAPINFO sets for the map
// just finished, or nil.
func (g *Game) mapFinale() *finale {
	mi := g.info()
	if mi == nil {
		return nil
	}
	lines := mi.InterText
	if g.secretExit && mi.InterTextSecret != nil {
		lines = mi.InterTextSecret
	}
	if len(lines) == 1 && lines[0] == "clear" {
		lines = nil
	}
	if len(lines) == 0 && !mi.Ends() {
		return nil
	}
	f := &finale{v: g.v, snd: g.snd, mode: g.mode, text: strings.Join(lines, "\n"), endGame: mi.Ends()}
	f.flat = mi.InterBackdrop
	if f.flat == "" {
		f.flat = "SLIME16"
		if g.mode != game.Commercial {
			f.flat = episodeFlats[min(max(g.episode, 1), 4)-1]
		}
	}
	switch {
	case mi.EndPic != "":
		f.picture = mi.EndPic
	case mi.EndBunny:
		f.picture = "PFUB2"
	case mi.EndCast:
		f.picture = "BOSSBACK"
	case mi.EndGame:
		f.picture = "CREDIT"
	}
	music := "victor"
	if g.mode == game.Commercial {
		music = "read_m"
	}
	if mi.InterMusic != "" {
		music = strings.TrimPrefix(strings.ToUpper(mi.InterMusic), "D_")
	}
	g.snd.playMusic(music, true)
	if f.text == "" {
		f.stage = 1 // straight to the picture
	}
	return f
}

const textSpeed = 3

// tick returns true when the finale is over.
func (f *finale) tick(pressed bool) bool {
	f.count++
	if f.stage == 0 {
		shown := f.count / textSpeed
		if pressed {
			if shown < len(f.text) {
				f.count = len(f.text) * textSpeed
				return false
			}
			if f.picture != "" {
				f.stage = 1
				f.snd.local("swtchn")
				return false
			}
			return true
		}
		return false
	}
	return pressed
}

func (f *finale) draw() {
	if f.stage == 1 {
		f.v.named(0, 0, f.picture)
		return
	}
	if f.v.gfx.FlatNumFor(f.flat) >= 0 {
		f.v.flatFill(f.flat)
	} else {
		f.v.named(0, 0, f.flat) // UMAPINFO backdrops may be pictures
	}
	n := min(f.count/textSpeed, len(f.text))
	f.v.text(10, 10, f.text[:n])
}
