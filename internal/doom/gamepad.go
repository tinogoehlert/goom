package doom

import (
	"math"

	"github.com/tinogoehlert/goom/internal/game"
	"github.com/tinogoehlert/goom/internal/platform"
)

func isPadKey(k platform.Key) bool { return k >= platform.KeyPadA && k <= platform.KeyPadRight }

// padMenuKey maps a button to its key outside the level.
func (g *Game) padMenuKey(k platform.Key) platform.Key {
	switch k {
	case platform.KeyPadUp:
		return platform.KeyUp
	case platform.KeyPadDown:
		return platform.KeyDown
	case platform.KeyPadLeft:
		return platform.KeyLeft
	case platform.KeyPadRight:
		return platform.KeyRight
	case platform.KeyPadStart:
		return platform.KeyEscape
	case platform.KeyPadA, platform.KeyPadRT:
		if g.menu.prompt != "" && g.menu.promptYN {
			return 'y'
		}
		return platform.KeyEnter
	case platform.KeyPadB:
		if g.menu.prompt != "" && g.menu.promptYN {
			return 'n'
		}
		if g.menu.active && g.menu.page.parent == nil {
			return platform.KeyEscape
		}
		return platform.KeyBackspace
	}
	return platform.KeyNone
}

// padDown reports whether the button was used.
func (g *Game) padDown(k platform.Key) bool {
	if !isPadKey(k) {
		return false
	}
	if g.menu.visible() || g.state != stateLevel {
		if mk := g.padMenuKey(k); mk != platform.KeyNone {
			g.keyDown(platform.Event{Type: platform.EvKeyDown, Key: mk})
		}
		return true
	}
	switch k {
	case platform.KeyPadStart:
		g.keyDown(platform.Event{Type: platform.EvKeyDown, Key: platform.KeyEscape})
	case platform.KeyPadBack:
		g.am.toggle(g.player)
	case platform.KeyPadLB, platform.KeyPadLeft:
		g.cycleWeapon(false)
	case platform.KeyPadRB, platform.KeyPadRight, platform.KeyPadY:
		g.cycleWeapon(true)
	default:
		g.keys[k] = true // A, X, triggers, stick clicks are held buttons
	}
	return true
}

// padCurve makes small stick motion finer.
func padCurve(v float64) float64 { return math.Copysign(v*v, v) }

func (g *Game) addPad(cmd *game.TicCmd) {
	pad := g.plat.Pad()
	cmd.Forward -= int(math.Round(pad.LY * float64(game.ForwardMove[1])))
	cmd.Side += int(math.Round(pad.LX * float64(game.SideMove[1])))
	cmd.AngleTurn -= int(padCurve(pad.RX) * float64(game.AngleTurn[1]) * 1.6)
	cmd.Attack = cmd.Attack || g.down(platform.KeyPadRT)
	cmd.Use = cmd.Use || g.down(platform.KeyPadA, platform.KeyPadX)
}
