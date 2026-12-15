package doom

import (
	"fmt"

	"github.com/tinogoehlert/goom/internal/game"
	"github.com/tinogoehlert/goom/internal/platform"
)

func (g *Game) mapExists(ep, m int) bool {
	if m < 1 || (g.mode != game.Commercial && (ep < 1 || m > 9)) {
		return false
	}
	return g.arch.Has(game.MapName(g.mode, ep, m))
}

func (g *Game) startTitle() {
	g.state = stateTitle
	g.world = nil
	g.titlePage, g.titleTics = 0, 0
	g.snd.stopAll()
	g.plat.SetMouseGrab(false)
	if g.mode == game.Commercial {
		g.snd.playMusic("dm2ttl", false)
	} else {
		g.snd.playMusic("intro", false)
	}
}

func (g *Game) newGame(episode, mapNum, skill int) {
	if err := g.startGame(episode, mapNum, skill); err != nil {
		g.menu.message(err.Error() + "\n\npress a key.")
	}
}

func (g *Game) startGame(episode, mapNum, skill int) error {
	if !g.mapExists(episode, mapNum) {
		return fmt.Errorf("map %s not found", game.MapName(g.mode, episode, mapNum))
	}
	g.episode, g.mapNum, g.skill = episode, mapNum, skill
	g.player = game.NewPlayer()
	return g.loadLevel()
}

func (g *Game) loadLevel() error {
	g.snd.stopAll()
	if g.player.Mo != nil && g.player.State != game.PlayerReborn {
		g.player.PrepareForNextLevel()
	}
	var cfg game.Config
	if g.netGame() {
		cfg = g.netConfig()
	} else {
		cfg = game.SinglePlayer(g.mode, g.episode, g.mapNum, g.skill, g.player,
			game.Flags{NoMonsters: g.opts.NoMonsters, Fast: g.opts.Fast, Respawn: g.opts.Respawn})
	}
	w, err := game.NewWorld(g.arch, g.gfx, cfg, g.snd)
	if err != nil {
		return err
	}
	g.world = w
	g.enterLevel()
	return nil
}

// enterLevel shows the new or loaded g.world.
func (g *Game) enterLevel() {
	w := g.world
	g.r.SetLevel(w)
	g.state = stateLevel
	g.am.active = false
	g.stbar.msgTics = 0
	g.keys = map[platform.Key]bool{}
	g.paused = false
	g.attachExtensions()
	g.snd.playMusic(levelMusic(g.mode, g.episode, g.mapNum), true)
}

// nextMap returns 0 when the episode ends.
func (g *Game) nextMap(secret bool) int {
	m := g.mapNum
	if g.mode == game.Commercial {
		switch {
		case secret && m == 15:
			return 31
		case secret && m == 31:
			return 32
		case m == 31 || m == 32:
			return 16
		case m == 30:
			return 0
		}
		return m + 1
	}
	switch {
	case m == 8:
		return 0
	case secret:
		return 9
	case m == 9:
		return [4]int{4, 6, 7, 3}[min(max(g.episode, 1), 4)-1]
	}
	return m + 1
}

func (g *Game) finishLevel() {
	w := g.world
	p := g.player
	next := g.nextMap(w.SecretExit)
	st := levelStats{mode: g.mode, episode: g.episode, last: g.mapNum, next: next,
		kills: p.KillCount, totalKills: w.TotalKills, items: p.ItemCount, totalItems: w.TotalItems,
		secret: p.SecretCount, totalSecret: w.TotalSecrets, tics: w.LevelTime}
	g.snd.stopAll()
	p.PrepareForNextLevel()
	g.plat.SetMouseGrab(false)
	g.inter = newIntermission(g.v, g.snd, st)
	g.state = stateIntermission
	g.finNext = next
}

func (g *Game) afterIntermission() error {
	last := g.mapNum
	needsFinale := false
	if g.mode == game.Commercial {
		switch last {
		case 6, 11, 20, 30:
			needsFinale = true
		case 15, 31:
			needsFinale = g.finNext > 30
		}
	} else {
		needsFinale = g.finNext == 0
	}
	if needsFinale {
		g.fin = newFinale(g.v, g.snd, g.mode, g.episode, last)
		g.state = stateFinale
		return nil
	}
	return g.toNextMap()
}

func (g *Game) toNextMap() error {
	if g.finNext == 0 || !g.mapExists(g.episode, g.finNext) {
		if g.netGame() {
			g.leaveNetGame("the game is over")
			return nil
		}
		g.startTitle()
		return nil
	}
	g.mapNum = g.finNext
	return g.loadLevel()
}
