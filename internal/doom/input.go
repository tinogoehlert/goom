package doom

import (
	"strings"

	"github.com/tinogoehlert/goom/internal/game"
	"github.com/tinogoehlert/goom/internal/platform"
)

func (g *Game) event(e platform.Event) {
	switch e.Type {
	case platform.EvQuit:
		g.quit = true
	case platform.EvFocusLost:
		g.keys = map[platform.Key]bool{}
	case platform.EvMouseMove:
		g.mouseDX += e.DX
	case platform.EvKeyUp:
		g.keys[e.Key] = false
		if g.state == stateLevel {
			g.am.key(e.Key, false)
		}
	case platform.EvKeyDown:
		g.keyDown(e)
	}
}

func (g *Game) keyDown(e platform.Event) {
	k := e.Key
	if g.padDown(k) {
		return
	}
	if g.state == stateTitle && !g.menu.visible() && k != platform.KeyF1 && k != platform.KeyF3 && k != platform.KeyF9 {
		if k == platform.KeyWheelUp || k == platform.KeyWheelDown {
			return
		}
		g.menu.open()
		return
	}
	if g.menu.key(e) {
		return
	}
	switch g.state {
	case stateIntermission, stateFinale:
		g.pressed = true
		return
	case stateLevel:
	default:
		return
	}
	if e.Char != 0 && !g.netGame() && g.checkCheat(byte(strings.ToLower(string(e.Char))[0])) {
		return
	}
	if g.am.key(k, true) {
		return
	}
	switch k {
	case platform.KeyTab:
		g.am.toggle(g.player)
		return
	case platform.KeyPause:
		g.paused = !g.paused && !g.netGame()
		return
	case platform.KeyF12:
		g.shotReq = true
		return
	case platform.KeyF10:
		g.menu.quit()
		return
	case platform.KeyF11:
		g.settings.Gamma = (g.settings.Gamma + 1) % gammaLevels
		g.stbar.msg, g.stbar.msgTics = gammaMessages[g.settings.Gamma], messageTics
		return
	case platform.KeyWheelUp, platform.KeyWheelDown:
		g.cycleWeapon(k == platform.KeyWheelUp)
		return
	}
	if k >= '1' && k <= '7' {
		g.weapon = int(k - '1')
	}
	g.keys[k] = true
}

func (g *Game) cycleWeapon(next bool) {
	order := []game.WeaponType{game.WpFist, game.WpChainsaw, game.WpPistol, game.WpShotgun, game.WpSuperShotgun,
		game.WpChaingun, game.WpMissile, game.WpPlasma, game.WpBFG}
	p := g.player
	cur := 0
	for i, w := range order {
		if w == p.ReadyWeapon {
			cur = i
		}
	}
	for n := 1; n < len(order); n++ {
		i := cur - n
		if next {
			i = cur + n
		}
		w := order[(i+len(order)*2)%len(order)]
		if p.WeaponOwned[w] {
			p.PendingWeapon = w
			return
		}
	}
}

func (g *Game) down(keys ...platform.Key) bool {
	for _, k := range keys {
		if g.keys[k] {
			return true
		}
	}
	return false
}

// mouseTurn is in angle units >> 16.
func (g *Game) mouseTurn() int {
	return -g.mouseDX * (g.settings.MouseSens + 5) * 16 / 10
}

func (g *Game) buildCmd() game.TicCmd {
	var cmd game.TicCmd
	run := 0
	if g.down(platform.KeyShift) != (g.settings.AlwaysRun || g.opts.AlwaysRun) {
		run = 1
	}
	strafe := g.down(platform.KeyAlt)
	left, right := g.down(platform.KeyLeft), g.down(platform.KeyRight)
	if left || right {
		g.turnHeld++
	} else {
		g.turnHeld = 0
	}
	turnSpeed := run
	if g.turnHeld < 6 {
		turnSpeed = 2
	}
	if strafe {
		if right {
			cmd.Side += game.SideMove[run]
		}
		if left {
			cmd.Side -= game.SideMove[run]
		}
	} else {
		if right {
			cmd.AngleTurn -= game.AngleTurn[turnSpeed]
		}
		if left {
			cmd.AngleTurn += game.AngleTurn[turnSpeed]
		}
	}
	if g.down(platform.KeyUp, 'w') {
		cmd.Forward += game.ForwardMove[run]
	}
	if g.down(platform.KeyDown, 's') {
		cmd.Forward -= game.ForwardMove[run]
	}
	if g.down('d', '.') {
		cmd.Side += game.SideMove[run]
	}
	if g.down('a', ',') {
		cmd.Side -= game.SideMove[run]
	}
	cmd.Attack = g.down(platform.KeyCtrl, platform.KeyMouse1)
	cmd.Use = g.down(' ', 'e', platform.KeyMouse2)
	if g.down(platform.KeyMouse3) {
		cmd.Forward += game.ForwardMove[run]
	}
	if g.weapon >= 0 {
		cmd.ChangeWeapon = true
		cmd.Weapon = game.WeaponType(g.weapon)
		g.weapon = -1
	}
	g.addPad(&cmd)
	g.keyTurn = cmd.AngleTurn
	cmd.AngleTurn += g.mouseTurn()
	g.mouseDX = 0
	const maxMove = 0x32
	cmd.Forward = min(max(cmd.Forward, -maxMove), maxMove)
	cmd.Side = min(max(cmd.Side, -maxMove), maxMove)
	return cmd
}
