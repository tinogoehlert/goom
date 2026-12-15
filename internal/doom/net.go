package doom

import (
	"fmt"

	"github.com/tinogoehlert/goom/internal/fixed"
	"github.com/tinogoehlert/goom/internal/game"
	"github.com/tinogoehlert/goom/internal/netgame"
)

// maxAhead is how far input may run ahead of the slowest peer.
const maxAhead = 8

// netState: every state change (levels, intermission, finale) is driven
// by the tic stream, so all peers do it at the same tic.
type netState struct {
	s        *netgame.Session
	settings netgame.Settings
	players  [game.MaxPlayers]*game.Player
	maketic  int   // next tic to generate input for
	gametic  int   // next tic to execute
	turns    []int // AngleTurn of generated commands, index = tic
	buttons  [game.MaxPlayers]bool
	stalled  int // tics without a bundle to run
	desynced bool
}

func (g *Game) netGame() bool { return g.net != nil }

func (g *Game) startNetGame() error {
	n := g.net
	st := n.settings
	for i, in := range n.s.InGame() {
		if in {
			n.players[i] = game.NewPlayer()
		}
	}
	g.opts.NoMonsters, g.opts.Fast, g.opts.Respawn = st.NoMonsters, st.Fast, st.Respawn
	ep, m := max(st.Episode, 1), max(st.Map, 1)
	if g.mode == game.Commercial {
		ep = 1
	}
	if !g.mapExists(ep, m) {
		return fmt.Errorf("map %s not found", game.MapName(g.mode, ep, m))
	}
	g.episode, g.mapNum, g.skill = ep, m, st.Skill
	g.player = n.players[n.s.Slot()]
	return g.loadLevel()
}

func (g *Game) netConfig() game.Config {
	n := g.net

	cfg := game.Config{Mode: g.mode, Episode: g.episode, Map: g.mapNum, Skill: g.skill,
		Flags:   game.Flags{NoMonsters: g.opts.NoMonsters, Fast: g.opts.Fast, Respawn: g.opts.Respawn},
		NetGame: true, Deathmatch: n.settings.Deathmatch, Console: n.s.Slot()}
	for i, p := range n.players {
		if p == nil {
			continue
		}
		if p.Mo != nil && p.State != game.PlayerReborn {
			p.PrepareForNextLevel()
		}
		cfg.Players[i] = p
	}
	return cfg
}

func (g *Game) netTick() error {
	n := g.net
	if err := n.s.Err(); err != nil {
		g.leaveNetGame(err.Error())
		return nil
	}
	if n.maketic-n.gametic < maxAhead {
		cmd := g.localCmd()
		n.s.SendLocal(n.maketic, cmd)
		n.turns = append(n.turns, cmd.AngleTurn)
		n.maketic++
	}
	n.s.Poll()
	for _, m := range n.s.Messages() {
		g.stbar.msg, g.stbar.msgTics = m, messageTics
	}
	if d := n.s.Desync(); d >= 0 && !n.desynced {
		n.desynced = true
		g.stbar.msg, g.stbar.msgTics = fmt.Sprintf("consistency failure at tic %d", d), 4*messageTics
	}

	g.simulated = false
	// up to three tics to catch up
	for ran := 0; ran < 3; ran++ {
		b, ok := n.s.Ready(n.gametic)
		if !ok {
			break
		}
		if ran > 0 && n.maketic-n.gametic <= 2 {
			break // not behind, keep the pace
		}
		if err := g.runBundle(b); err != nil {
			return err
		}
		n.gametic++
		if g.net == nil {
			return nil // the game ended
		}
	}
	return nil
}

func (g *Game) localCmd() game.TicCmd {
	switch {
	case g.menu.visible():
		g.mouseDX = 0
		g.keyTurn = 0
		return game.TicCmd{}
	case g.state == stateLevel:
		return g.buildCmd()
	default:
		// any player's use advances intermission and finale
		pressed := g.pressed
		g.pressed = false
		g.mouseDX = 0
		return game.TicCmd{Use: pressed}
	}
}

func (n *netState) pressedEdge(b netgame.Bundle) bool {
	edge := false
	for i, c := range b.Cmds {
		down := c.Attack || c.Use
		if down && !n.buttons[i] {
			edge = true
		}
		n.buttons[i] = down
	}
	return edge
}

func (g *Game) runBundle(b netgame.Bundle) error {
	n := g.net
	for i := 0; i < game.MaxPlayers; i++ {
		if b.Left&(1<<i) == 0 || n.players[i] == nil {
			continue
		}
		if g.world != nil {
			g.world.PlayerLeft(i)
		}
		n.players[i] = nil
		name := n.s.Names()[i]
		if name == "" {
			name = game.PlayerName(i)
		}
		g.stbar.msg, g.stbar.msgTics = name+" left the game", messageTics
	}
	edge := n.pressedEdge(b)
	switch g.state {
	case stateLevel:
		g.simulated = true
		w := g.world
		w.Tick(b.Cmds[:]...)
		if n.s.ChecksumDue(n.gametic) {
			n.s.ReportChecksum(n.gametic, w.Checksum())
		}
		g.stbar.tick(w)
		g.am.tick(g.player)
		g.snd.update(g.player.Mo)
		if w.ExitLevel {
			g.finishLevel()
		}
	case stateIntermission:
		if g.inter.tick(edge) {
			return g.afterIntermission()
		}
	case stateFinale:
		if g.fin.tick(edge) {
			if g.fin.endGame {
				g.leaveNetGame("the game is over")
				return nil
			}
			return g.toNextMap()
		}
	}
	return nil
}

// pendingTurn is the turning sent but not yet run.
func (g *Game) pendingTurn() int {
	n := g.net
	t := 0
	for i := n.gametic; i < n.maketic && i < len(n.turns); i++ {
		t += n.turns[i]
	}
	return t
}

func (g *Game) netView(p *game.Player, frac fixed.Fixed) fixed.Angle {
	if !p.CanTurn() {
		return 0
	}
	keyPart := 0
	if g.simulated {
		keyPart = int(fixed.Mul(fixed.Fixed(g.keyTurn), fixed.One-frac))
	}
	return fixed.Angle((g.pendingTurn() + g.mouseTurn() - keyPart) << 16)
}

func (g *Game) leaveNetGame(why string) {
	if g.net == nil {
		return
	}
	g.net.s.Close()
	g.net = nil
	g.startTitle()
	g.menu.message(why + "\n\npress a key.")
}
