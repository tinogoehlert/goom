package doom

import (
	"fmt"
	"strings"

	"github.com/tinogoehlert/goom/internal/game"
)

func (g *Game) checkCheat(c byte) bool {
	g.cheat += string(c)
	if len(g.cheat) > 16 {
		g.cheat = g.cheat[len(g.cheat)-16:]
	}
	if g.skill == game.SkillNightmare {
		return false
	}
	w := g.world
	msg := ""
	has := func(code string) bool { return strings.HasSuffix(g.cheat, code) }
	switch {
	case has("iddqd"):
		msg = w.CheatGod()
	case has("idkfa"):
		msg = w.CheatAmmo(true)
	case has("idfa"):
		msg = w.CheatAmmo(false)
	case has("idclip"), has("idspispopd"):
		msg = w.CheatNoClipToggle()
	case has("idchoppers"):
		msg = w.CheatChainsaw()
	case has("iddt"):
		g.am.showAll = !g.am.showAll
	case has("idmypos"):
		if p := g.player; p.Mo != nil {
			msg = fmt.Sprintf("ang=0x%x;x,y=(0x%x,0x%x)", uint32(p.Mo.Angle), int32(p.Mo.X), int32(p.Mo.Y))
		}
	case len(g.cheat) >= 9 && g.cheat[len(g.cheat)-9:len(g.cheat)-1] == "idbehold":
		msg = w.CheatPower(c)
	case len(g.cheat) >= 8 && strings.HasPrefix(g.cheat[len(g.cheat)-8:], "idclev"):
		a, b := g.cheat[len(g.cheat)-2], g.cheat[len(g.cheat)-1]
		if a < '0' || a > '9' || b < '0' || b > '9' {
			return false
		}
		ep, m := int(a-'0'), int(b-'0')
		if g.mode == game.Commercial {
			ep, m = 1, int(a-'0')*10+int(b-'0')
		}
		if g.mapExists(ep, m) {
			g.cheat = ""
			g.episode, g.mapNum = ep, m
			g.loadLevel()
			g.stbar.msg, g.stbar.msgTics = "Changing Level...", messageTics
		}
		return true
	default:
		return false
	}
	if msg != "" {
		g.stbar.msg, g.stbar.msgTics = msg, messageTics
	}
	g.cheat = ""
	return true
}
