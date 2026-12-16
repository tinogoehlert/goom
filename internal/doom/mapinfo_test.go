package doom

import (
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"github.com/tinogoehlert/goom/internal/game"
	"github.com/tinogoehlert/goom/internal/gfx"
	"github.com/tinogoehlert/goom/internal/mapinfo"
	"github.com/tinogoehlert/goom/internal/wad"
)

// testGame is a Game without a window, enough for the level flow.
func testGame(t *testing.T, files ...string) *Game {
	t.Helper()
	a, err := wad.Open(files...)
	if err != nil {
		t.Skip(err)
	}
	g, err := gfx.Load(a)
	if err != nil {
		t.Fatal(err)
	}
	gm := &Game{arch: a, gfx: g, mode: game.DetectMode(a)}
	gm.v = newVideo(make([]byte, 640*400), 640, 400, g)
	gm.snd = newSounds(nil, a)
	gm.loadLumpInfo()
	return gm
}

func (g *Game) at(ep, m int) *Game { g.episode, g.mapNum = ep, m; return g }

func TestMapInfoFlow(t *testing.T) {
	g := testGame(t, filepath.Join("..", "..", "data", "DOOM1.WAD"))
	g.mapInfo = mapinfo.New()
	err := g.mapInfo.Parse(`
map E1M2 { levelname = "Detour" next = "E1M5" nextsecret = "E1M9" partime = 42 }
map E1M5 { intertext = "So far,", "so good." endpic = "CREDIT" }
map E1M6 { intertext = clear }
map E1M9 { next = "E1M3" episode = "M_EPI2", "Bonus", "b" }
`)
	if err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		ep, m  int
		secret bool
		want   mapRef
	}{
		{1, 2, false, mapRef{1, 5}},
		{1, 2, true, mapRef{1, 9}},
		{1, 9, false, mapRef{1, 3}},
		{1, 5, false, mapRef{}},     // endpic ends the game
		{1, 3, true, mapRef{1, 9}},  // vanilla secret exit
		{1, 8, false, mapRef{}},     // vanilla episode end
		{1, 4, false, mapRef{1, 5}}, // vanilla
	}
	for _, c := range cases {
		if got := g.at(c.ep, c.m).nextMap(c.secret); got != c.want {
			t.Errorf("E%dM%d secret %v: next %v, want %v", c.ep, c.m, c.secret, got, c.want)
		}
	}
	if got := g.at(1, 2).levelTitle(); got != "E1M2: Detour" {
		t.Errorf("title %q", got)
	}
	if p := g.parTime(1, 2); p != 42 {
		t.Errorf("par E1M2 %d", p)
	}
	if p := g.parTime(1, 3); p != 120 {
		t.Errorf("par E1M3 %d, want vanilla 120", p)
	}
	f := g.at(1, 5).mapFinale()
	if f == nil || f.text != "So far,\nso good." || f.picture != "CREDIT" || !f.endGame {
		t.Errorf("finale E1M5: %+v", f)
	}
	if f := g.at(1, 6).mapFinale(); f != nil {
		t.Errorf("finale E1M6: %+v", f)
	}
	eps := g.episodes()
	if len(eps) != 4 || eps[3].name != "Bonus" || eps[3].start != (mapRef{1, 9}) || eps[3].key != 'b' {
		t.Errorf("episodes %+v", eps)
	}
}

// TestSigil plays through the SIGIL map order. GOOM_TEST_SIGIL names a
// folder with doom.wad, SIGIL_V1_23.wad and SIGIL_II_V1_0.WAD.
func TestSigil(t *testing.T) {
	dir := os.Getenv("GOOM_TEST_SIGIL")
	if dir == "" {
		t.Skip("GOOM_TEST_SIGIL not set")
	}
	g := testGame(t, filepath.Join(dir, "doom.wad"), filepath.Join(dir, "SIGIL_V1_23.wad"), filepath.Join(dir, "SIGIL_II_V1_0.WAD"))
	for _, ep := range []int{5, 6} {
		var order []mapRef
		for r, n := (mapRef{ep, 1}), 0; r != (mapRef{}) && n < 12; n++ {
			order = append(order, r)
			secret := r.m == 6 && ep == 5 || r.m == 3 && ep == 6
			r = g.at(r.ep, r.m).nextMap(secret && !seen(order[:len(order)-1], mapRef{ep, 9}))
		}
		t.Logf("E%d: %v", ep, order)
		if len(order) != 9 || order[len(order)-1] != (mapRef{ep, 8}) {
			t.Errorf("E%d order %v", ep, order)
		}
	}
	if p := g.parTime(5, 1); p != 90 {
		t.Errorf("E5M1 par %d, want 90 from DEHACKED", p)
	}
	if p := g.parTime(6, 1); p != 480 {
		t.Errorf("E6M1 par %d, want 480", p)
	}
	if hp := game.ThingHealth(game.MTSpider); hp != 9000 {
		t.Errorf("spider health %d, want 9000 from DEHACKED", hp)
	}
	w, err := game.NewWorld(g.arch, g.gfx, game.SinglePlayer(g.mode, 6, 8, game.SkillMedium, game.NewPlayer(), game.Flags{}), nil)
	if err != nil {
		t.Fatal(err)
	}
	g.at(6, 8).applyMapInfo(w)
	if w.Sky != "SKY6" || !w.NoBossActions {
		t.Errorf("E6M8 sky %q boss actions off %v", w.Sky, w.NoBossActions)
	}
	if f := g.at(5, 8).mapFinale(); f == nil || f.picture != "CREDIT" || !f.endGame || len(f.text) < 100 {
		t.Errorf("E5M8 finale %+v", f)
	}

	out := os.Getenv("GOOM_SHOT_DIR")
	shot := func(name string) {
		if out == "" {
			return
		}
		pal := make(color.Palette, 256)
		for i, c := range g.gfx.Palettes[0] {
			pal[i] = color.RGBA{c[0], c[1], c[2], 255}
		}
		img := image.NewPaletted(image.Rect(0, 0, 640, 400), pal)
		copy(img.Pix, g.v.screen)
		f, _ := os.Create(filepath.Join(out, name))
		png.Encode(f, img)
		f.Close()
	}
	g.at(5, 6)
	next := g.nextMap(true)
	st := levelStats{mode: g.mode, episode: 5, hasNext: true, par: g.parTime(5, 6),
		exitPic: g.info().ExitPic, kills: 3, totalKills: 4, tics: 35 * 200}
	st.lastPic, st.lastTitle = g.levelPic(mapRef{5, 6})
	st.nextPic, st.nextTitle = g.levelPic(next)
	in := newIntermission(g.v, g.snd, st)
	for range 600 {
		in.tick(false)
	}
	g.v.clear()
	in.draw()
	shot("sigil-inter.png")
	f := g.at(5, 8).mapFinale()
	f.count = 10000
	g.v.clear()
	f.draw()
	shot("sigil-finale.png")
}

func seen(rs []mapRef, r mapRef) bool {
	for _, x := range rs {
		if x == r {
			return true
		}
	}
	return false
}
