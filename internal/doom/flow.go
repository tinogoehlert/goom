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
	g.applyMapInfo(w)
	g.attachExtensions()
	g.snd.playMusic(g.musicFor(g.episode, g.mapNum), true)
}

// nextMap returns the zero mapRef when the game or episode ends.
func (g *Game) nextMap(secret bool) mapRef {
	if mi := g.info(); mi != nil {
		if mi.Ends() {
			return mapRef{}
		}
		name := mi.Next
		if secret && mi.NextSecret != "" {
			name = mi.NextSecret
		}
		if r, ok := g.parseMap(name); ok {
			return r
		}
	}
	ep, m := g.episode, g.mapNum
	if g.mode == game.Commercial {
		switch {
		case secret && m == 15:
			return mapRef{1, 31}
		case secret && m == 31:
			return mapRef{1, 32}
		case m == 31 || m == 32:
			return mapRef{1, 16}
		case m == 30:
			return mapRef{}
		}
		return mapRef{1, m + 1}
	}
	switch {
	case m == 8:
		return mapRef{}
	case secret:
		return mapRef{ep, 9}
	case m == 9:
		return mapRef{ep, [4]int{4, 6, 7, 3}[min(max(ep, 1), 4)-1]}
	}
	return mapRef{ep, m + 1}
}

func (g *Game) finishLevel() {
	w := g.world
	p := g.player
	next := g.nextMap(w.SecretExit)
	g.finNext, g.secretExit = next, w.SecretExit
	g.snd.stopAll()
	p.PrepareForNextLevel()
	g.plat.SetMouseGrab(false)
	if mi := g.info(); mi != nil && mi.NoIntermission {
		g.afterIntermission()
		return
	}
	st := levelStats{mode: g.mode, episode: g.episode, hasNext: next != mapRef{},
		kills: p.KillCount, totalKills: w.TotalKills, items: p.ItemCount, totalItems: w.TotalItems,
		secret: p.SecretCount, totalSecret: w.TotalSecrets, tics: w.LevelTime,
		par: g.parTime(g.episode, g.mapNum)}
	st.lastPic, st.lastTitle = g.levelPic(mapRef{g.episode, g.mapNum})
	st.nextPic, st.nextTitle = g.levelPic(next)
	if mi := g.info(); mi != nil {
		st.exitPic = mi.ExitPic
	}
	if mi := g.mapInfo.Map(g.mapName(next)); mi != nil && mi.EnterPic != "" {
		st.enterPic = mi.EnterPic
	}
	g.inter = newIntermission(g.v, g.snd, st)
	g.state = stateIntermission
}

func (g *Game) afterIntermission() error {
	if f := g.mapFinale(); f != nil {
		g.fin = f
		g.state = stateFinale
		return nil
	}
	last := g.mapNum
	needsFinale := false
	if mi := g.info(); mi != nil && len(mi.InterText) == 1 && mi.InterText[0] == "clear" {
		needsFinale = false
	} else if g.mode == game.Commercial {
		switch last {
		case 6, 11, 20, 30:
			needsFinale = true
		case 15, 31:
			needsFinale = g.finNext.m > 30
		}
	} else {
		needsFinale = g.finNext == mapRef{}
	}
	if needsFinale {
		g.fin = newFinale(g.v, g.snd, g.mode, g.episode, last)
		g.state = stateFinale
		return nil
	}
	return g.toNextMap()
}

func (g *Game) toNextMap() error {
	if !g.mapExists(g.finNext.ep, g.finNext.m) {
		if g.netGame() {
			g.leaveNetGame("the game is over")
			return nil
		}
		g.startTitle()
		return nil
	}
	g.episode, g.mapNum = g.finNext.ep, g.finNext.m
	return g.loadLevel()
}
