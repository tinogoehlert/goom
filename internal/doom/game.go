// Package doom is the front end: game loop, menus, HUD, intermission, finale.
package doom

import (
	"fmt"
	"os"
	"time"

	"github.com/tinogoehlert/goom/internal/fixed"
	"github.com/tinogoehlert/goom/internal/game"
	"github.com/tinogoehlert/goom/internal/gfx"
	"github.com/tinogoehlert/goom/internal/mapinfo"
	"github.com/tinogoehlert/goom/internal/netgame"
	"github.com/tinogoehlert/goom/internal/platform"
	"github.com/tinogoehlert/goom/internal/render"
	"github.com/tinogoehlert/goom/internal/wad"
)

type Options struct {
	Files       []string // IWAD followed by PWADs
	Scale       int      // render height is 200*Scale
	Aspect      [2]int   // window aspect ratio, 0 for 4:3
	WindowScale int
	Fullscreen  bool
	Episode     int
	Map         int // 0 starts at the title screen
	Skill       int
	NoMonsters  bool
	Fast        bool
	Respawn     bool
	NoSound     bool
	NoMusic     bool
	SoundFont   string
	AlwaysRun   bool
	ShotPath    string // write a screenshot after ShotTics tics and quit
	ShotTics    int
	Keys        string // scripted key presses for ShotPath, "tic:key,..."

	Net         *netgame.Session // set for a net game
	NetSettings netgame.Settings

	Extensions []Extension // e.g. k8s_doom, single player only
}

type gameState int

const (
	stateTitle gameState = iota
	stateLevel
	stateIntermission
	stateFinale
)

type Game struct {
	opts  Options
	arch  *wad.Archive
	gfx   *gfx.Data
	mode  game.GameMode
	plat  *platform.Platform
	r     *render.Renderer
	v     *video
	snd   *sounds
	stbar *statusBar
	am    *automap
	menu  *menuSystem

	settings   settings
	state      gameState
	world      *game.World
	player     *game.Player
	episode    int
	mapNum     int
	skill      int
	inter      *intermission
	fin        *finale
	finNext    mapRef // map after the intermission or finale
	secretExit bool
	mapInfo    *mapinfo.Info
	pars       game.Pars

	keys      map[platform.Key]bool
	mouseDX   int
	turnHeld  int
	keyTurn   int  // keyboard part of the last tic's turn, for view prediction
	simulated bool // the world advanced in the last tic
	pressed   bool // use/fire pressed since the last tic (for screens)
	weapon    int  // weapon key pressed, -1 none
	paused    bool
	cheat     string
	titlePage int
	titleTics int
	quit      bool
	quickSlot int // last used save slot, -1 none
	tics      int
	shotReq   bool

	net      *netState // nil in single player
	aimLabel string    // extension label of the thing under the crosshair
	aimMo    *game.Mobj
}

func New(opts Options) (*Game, error) {
	arch, err := wad.Open(opts.Files...)
	if err != nil {
		return nil, err
	}
	g, err := gfx.Load(arch)
	if err != nil {
		return nil, err
	}
	opts.Scale = max(opts.Scale, 1)
	w, h := 320*opts.Scale, 200*opts.Scale
	if a := opts.Aspect; a[0] > 0 && a[1] > 0 {
		w = fitWidth(a[0], a[1]) * opts.Scale
	}
	set := defaultSettings
	if opts.ShotPath == "" { // scripted runs use the defaults
		set = loadSettings(settingsPath())
	}
	plat, err := platform.New(platform.Config{Title: "goom", Width: w, Height: h, Scale: opts.WindowScale,
		Fullscreen: opts.Fullscreen || set.Fullscreen, NoSound: opts.NoSound, NoMusic: opts.NoMusic, SoundFont: opts.SoundFont})
	if err != nil {
		return nil, err
	}
	gm := &Game{opts: opts, arch: arch, gfx: g, mode: game.DetectMode(arch), plat: plat, settings: set,
		keys: map[platform.Key]bool{}, weapon: -1, quickSlot: -1}
	if icon := iconImage(g); icon != nil {
		plat.SetIcon(icon)
	}
	gm.r = render.New(w, h, g)
	gm.r.SetViewSize(32 * gm.r.Scale())
	gm.v = newVideo(gm.r.Screen, w, h, g)
	gm.snd = newSounds(plat, arch)
	gm.stbar = newStatusBar(gm.v, gm.borderFlat())
	gm.stbar.showMsg = set.Messages
	gm.am = newAutomap()
	gm.loadLumpInfo()
	gm.menu = newMenu(gm)
	gm.applyVolume()
	if opts.Net != nil {
		gm.net = &netState{s: opts.Net, settings: opts.NetSettings}
	}
	return gm, nil
}

func (g *Game) Close() {
	g.closeExtensions()
	if g.net != nil {
		g.net.s.Close()
	}
	if g.opts.ShotPath == "" { // scripted runs leave the settings alone
		g.settings.Fullscreen = g.plat.Fullscreen()
		if err := g.settings.save(settingsPath()); err != nil {
			fmt.Fprintln(os.Stderr, "goom: saving settings:", err)
		}
	}
	g.plat.Close()
}

func (g *Game) applyVolume() { g.plat.SetVolumes(g.settings.SfxVolume, g.settings.MusicVolume) }

func (g *Game) Run() error {
	if g.net != nil {
		if err := g.startNetGame(); err != nil {
			return err
		}
	} else if g.opts.Map > 0 {
		ep := max(g.opts.Episode, 1)
		if g.mode == game.Commercial {
			ep = 1
		}
		if err := g.startGame(ep, g.opts.Map, g.opts.Skill); err != nil {
			return err
		}
	} else {
		g.startTitle()
	}
	// 35 Hz simulation; frames in between are interpolated
	const ticDur = time.Second / game.TicRate
	last := time.Now()
	var acc time.Duration
	for !g.quit {
		g.plat.PollEvents(g.event)
		now := time.Now()
		acc += now.Sub(last)
		last = now
		if acc > 10*ticDur { // fell far behind, e.g. while loading a level
			acc = ticDur
		}
		for acc >= ticDur && !g.quit {
			if err := g.tick(); err != nil {
				return err
			}
			acc -= ticDur
		}
		if err := g.fitScreen(); err != nil {
			return err
		}
		g.drawFrame(fixed.Fixed(int64(acc) * int64(fixed.One) / int64(ticDur)))
	}
	return nil
}

func (g *Game) tick() error {
	g.tics++
	g.scriptedKeys()
	g.menu.tick()
	if g.netGame() {
		if g.state == stateLevel {
			g.plat.SetMouseGrab(!g.menu.visible())
		}
		return g.netTick()
	}
	pressed := g.pressed
	g.pressed = false
	switch g.state {
	case stateTitle:
		g.tickTitle()
	case stateLevel:
		g.plat.SetMouseGrab(!g.menu.visible() && !g.paused)
		g.simulated = false
		if g.menu.visible() || g.paused {
			g.mouseDX = 0
			return nil
		}
		g.simulated = true
		w := g.world
		g.ticExtensions()
		w.Tick(g.buildCmd())
		g.updateAimLabel()
		g.stbar.tick(w)
		g.am.tick(g.player)
		g.snd.update(g.player.Mo)
		if g.player.State == game.PlayerReborn {
			return g.loadLevel()
		}
		if w.ExitLevel {
			g.finishLevel()
		}
	case stateIntermission:
		if g.menu.visible() {
			return nil
		}
		if g.inter.tick(pressed || g.down(platform.KeyEnter)) {
			return g.afterIntermission()
		}
	case stateFinale:
		if g.menu.visible() {
			return nil
		}
		if g.fin.tick(pressed) {
			if g.fin.endGame {
				g.startTitle()
				return nil
			}
			return g.toNextMap()
		}
	}
	return nil
}

func (g *Game) titlePages() []string {
	switch g.mode {
	case game.Commercial:
		return []string{"TITLEPIC", "CREDIT"}
	case game.Retail:
		return []string{"TITLEPIC", "CREDIT", "HELP1"}
	default:
		return []string{"TITLEPIC", "CREDIT", "HELP2"}
	}
}

func (g *Game) tickTitle() {
	g.titleTics++
	limit := 5 * game.TicRate
	if g.titlePage == 0 {
		limit = 170
		if g.mode == game.Commercial {
			limit = 11 * game.TicRate
		}
	}
	if g.titleTics >= limit {
		g.titleTics = 0
		g.titlePage = (g.titlePage + 1) % len(g.titlePages())
	}
}

// viewFor predicts turning: the last keyboard turn is blended in, unsent
// mouse motion applied at once.
func (g *Game) viewFor(p *game.Player, frac fixed.Fixed) render.View {
	v := render.PlayerView(p)
	if g.netGame() {
		v.Angle += g.netView(p, frac)
		return v
	}
	if g.simulated && p.CanTurn() {
		keyPart := fixed.Mul(fixed.Fixed(g.keyTurn), fixed.One-frac)
		v.Angle += fixed.Angle((g.mouseTurn() - int(keyPart)) << 16)
	}
	return v
}

func (g *Game) drawFrame(frac fixed.Fixed) {
	pal := 0
	if g.state != stateLevel {
		g.v.clear()
	}
	switch g.state {
	case stateTitle:
		g.v.named(0, 0, g.titlePages()[g.titlePage])
	case stateLevel:
		p := g.player
		if !g.simulated {
			frac = fixed.One
		}
		restore := g.world.Interpolate(frac)
		if g.am.active {
			g.am.draw(g.v, g.world)
			g.v.text(0, 168-11, g.levelTitle())
		} else {
			g.r.RenderView(g.viewFor(p, frac))
			g.drawAimLabel()
		}
		restore()
		g.stbar.draw(g.world)
		g.stbar.drawMessage()
		if g.paused {
			g.v.named(126, 4, "M_PAUSE")
		}
		pal = paletteFor(p)
	case stateIntermission:
		g.inter.draw()
	case stateFinale:
		g.fin.draw()
	}
	g.menu.draw()
	g.plat.Present(g.r.Screen, gammaCorrect((*[256][3]byte)(&g.gfx.Palettes[pal]), g.settings.Gamma))
	if g.shotReq {
		g.shotReq = false
		name := fmt.Sprintf("goom%03d.png", g.tics%1000)
		if err := g.screenshot(name, pal); err == nil {
			g.stbar.msg, g.stbar.msgTics = "screen shot "+name, messageTics
		}
	}
	if g.opts.ShotPath != "" && g.tics >= g.opts.ShotTics {
		g.screenshot(g.opts.ShotPath, pal)
		g.quit = true
	}
}
