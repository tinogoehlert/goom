package doom

import (
	"fmt"

	"github.com/tinogoehlert/goom/internal/game"
)

var parTimes = [4][9]int{
	{30, 75, 120, 90, 165, 180, 180, 30, 165},
	{90, 90, 90, 120, 90, 360, 240, 30, 170},
	{90, 45, 90, 150, 90, 90, 165, 30, 135},
}

var parTimes2 = []int{
	30, 90, 120, 120, 90, 150, 120, 120, 270, 90,
	210, 150, 150, 150, 210, 150, 420, 150, 210, 150,
	240, 150, 180, 150, 150, 300, 330, 420, 300, 180,
	120, 30,
}

type levelStats struct {
	mode                game.GameMode
	episode             int
	hasNext             bool
	lastPic, lastTitle  string
	nextPic, nextTitle  string
	exitPic, enterPic   string // backgrounds, "" for the default
	kills, totalKills   int
	items, totalItems   int
	secret, totalSecret int
	tics                int
	par                 int // seconds, -1 for none
}

func defaultPar(mode game.GameMode, ep, m int) int {
	if mode == game.Commercial {
		if m >= 1 && m <= len(parTimes2) {
			return parTimes2[m-1]
		}
		return -1
	}
	if ep >= 1 && ep <= 3 && m >= 1 && m <= 9 {
		return parTimes[ep-1][m-1]
	}
	return -1
}

func percent(n, total int) int {
	if total <= 0 {
		return 100
	}
	return n * 100 / total
}

type intermission struct {
	v      *video
	snd    *sounds
	st     levelStats
	stage  int // 0 counting, 1 stats shown, 2 entering next level
	count  [4]int
	target [4]int
	step   int // which counter is running
	pause  int
	timer  int
}

func newIntermission(v *video, snd *sounds, st levelStats) *intermission {
	in := &intermission{v: v, snd: snd, st: st, pause: game.TicRate}
	in.target = [4]int{percent(st.kills, st.totalKills), percent(st.items, st.totalItems),
		percent(st.secret, st.totalSecret), st.tics / game.TicRate}
	if st.mode == game.Commercial {
		snd.playMusic("dm2int", true)
	} else {
		snd.playMusic("inter", true)
	}
	return in
}

// tick returns true once the intermission is over.
func (in *intermission) tick(pressed bool) bool {
	in.timer++
	switch in.stage {
	case 0:
		if pressed {
			in.count = in.target
			in.stage = 1
			in.snd.local("barexp")
			return false
		}
		if in.pause > 0 {
			in.pause--
			return false
		}
		i := in.step
		inc := 2
		if i == 3 {
			inc = 3
		}
		in.count[i] = min(in.count[i]+inc, in.target[i])
		if in.timer&3 == 0 {
			in.snd.local("pistol")
		}
		if in.count[i] >= in.target[i] {
			in.snd.local("barexp")
			in.step++
			in.pause = game.TicRate
			if in.step == 4 {
				in.stage = 1
			}
		}
	case 1:
		if pressed {
			in.stage = 2
			in.timer = 0
			in.snd.local("sgcock")
		}
	case 2:
		if pressed || in.timer > 4*game.TicRate {
			return true
		}
	}
	return false
}

// levelTitle draws the level name patch, or the name as text.
func (in *intermission) levelTitle(y int, patch, title string) int {
	if in.v.gfx.Patch(patch) != nil {
		return in.centered(y, patch)
	}
	in.v.textLarge(160-in.v.textWidth(title), y, title)
	return 16
}

func (in *intermission) background() {
	name := "INTERPIC"
	if in.st.mode != game.Commercial && in.st.episode <= 3 {
		name = fmt.Sprintf("WIMAP%d", in.st.episode-1)
	}
	if in.stage == 2 && in.st.enterPic != "" {
		name = in.st.enterPic
	} else if in.st.exitPic != "" {
		name = in.st.exitPic
	}
	if in.v.gfx.Patch(name) != nil {
		in.v.named(0, 0, name)
	} else {
		in.v.flatFill("FLOOR4_8")
	}
}

func (in *intermission) centered(y int, name string) int {
	w, h := in.v.patchSize(name)
	in.v.named(160-w/2, y, name)
	return h
}

// num draws right aligned, ending at x.
func (in *intermission) num(x, y, n, digits int) int {
	w, _ := in.v.patchSize("WINUM0")
	for i := 0; i == 0 || n > 0 || i < digits; i++ {
		x -= w
		in.v.named(x, y, fmt.Sprintf("WINUM%d", n%10))
		n /= 10
	}
	return x
}

func (in *intermission) time(x, y, secs int) {
	if secs < 0 {
		return
	}
	if secs >= 100*60 {
		w, _ := in.v.patchSize("WISUCKS")
		in.v.named(x-w, y, "WISUCKS")
		return
	}
	cw, _ := in.v.patchSize("WICOLON")
	x = in.num(x, y, secs%60, 2)
	x -= cw
	in.v.named(x, y, "WICOLON")
	in.num(x, y, secs/60, 1)
}

func (in *intermission) draw() {
	in.background()
	if in.stage == 2 {
		if in.st.hasNext {
			h := in.centered(2, "WIENTER")
			in.levelTitle(2+h*5/4, in.st.nextPic, in.st.nextTitle)
		}
		return
	}
	h := in.levelTitle(2, in.st.lastPic, in.st.lastTitle)
	in.centered(2+h*5/4, "WIF")

	_, nh := in.v.patchSize("WINUM0")
	lh := 3 * nh / 2
	pw, _ := in.v.patchSize("WIPCNT")
	labels := []string{"WIOSTK", "WIOSTI", "WISCRT2"}
	for i, l := range labels {
		y := 50 + i*lh
		in.v.named(50, y, l)
		if in.step > i || in.stage > 0 || (in.step == i && in.pause == 0) {
			in.v.named(320-50-pw, y, "WIPCNT")
			in.num(320-50-pw, y, in.count[i], 1)
		}
	}
	in.v.named(16, 168, "WITIME")
	if in.step >= 3 || in.stage > 0 {
		in.time(160-16, 168, in.count[3])
	}
	if par := in.st.par; par >= 0 {
		in.v.named(160+16, 168, "WIPAR")
		if in.step >= 3 || in.stage > 0 {
			in.time(320-16, 168, par)
		}
	}
}
