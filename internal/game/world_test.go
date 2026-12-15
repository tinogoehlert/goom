package game

import (
	"bytes"
	"math/rand"
	"os"
	"path/filepath"
	"testing"

	. "github.com/tinogoehlert/goom/internal/fixed"
	"github.com/tinogoehlert/goom/internal/gfx"
	"github.com/tinogoehlert/goom/internal/wad"
)

// TestFuzzPlay runs every map with random input to shake out panics.
func TestFuzzPlay(t *testing.T) {
	path := filepath.Join("..", "..", "data", "DOOM1.WAD")
	if _, err := os.Stat(path); err != nil {
		t.Skip("no IWAD")
	}
	a, err := wad.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	g, err := gfx.Load(a)
	if err != nil {
		t.Fatal(err)
	}
	rng := rand.New(rand.NewSource(1))
	for m := 1; m <= 9; m++ {
		for _, skill := range []int{SkillMedium, SkillNightmare} {
			p := NewPlayer()
			w, err := NewWorld(a, g, SinglePlayer(DetectMode(a), 1, m, skill, p, Flags{}), nil)
			if err != nil {
				t.Fatal(err)
			}
			w.CheatAmmo(true)
			deaths, cmd := 0, TicCmd{}
			for tic := 0; tic < 6000; tic++ {
				if tic%20 == 0 {
					cmd = TicCmd{Forward: rng.Intn(0x65) - 0x32, Side: rng.Intn(0x51) - 0x28,
						AngleTurn: rng.Intn(2560) - 1280, Attack: rng.Intn(2) == 0, Use: rng.Intn(3) == 0}
					if rng.Intn(4) == 0 {
						cmd.ChangeWeapon, cmd.Weapon = true, WeaponType(rng.Intn(7))
					}
				}
				w.Tick(cmd)
				cmd.ChangeWeapon = false
				if p.State == PlayerReborn {
					deaths++
					if w, err = NewWorld(a, g, SinglePlayer(DetectMode(a), 1, m, skill, p, Flags{}), nil); err != nil {
						t.Fatal(err)
					}
				}
				if w.ExitLevel {
					t.Logf("E1M%d skill %d: exit after %d tics", m, skill, tic)
					break
				}
			}
			t.Logf("E1M%d skill %d: deaths %d kills %d/%d", m, skill, deaths, p.KillCount, w.TotalKills)
		}
	}
}

func TestCombat(t *testing.T) {
	path := filepath.Join("..", "..", "data", "DOOM1.WAD")
	if _, err := os.Stat(path); err != nil {
		t.Skip("no IWAD")
	}
	a, _ := wad.Open(path)
	g, _ := gfx.Load(a)
	p := NewPlayer()
	w, err := NewWorld(a, g, SinglePlayer(DetectMode(a), 1, 1, SkillMedium, p, Flags{}), nil)
	if err != nil {
		t.Fatal(err)
	}
	w.Tick(TicCmd{})
	mo := p.Mo
	tx, ty := mo.X+Mul(128*One, Cos(mo.Angle)), mo.Y+Mul(128*One, Sin(mo.Angle))
	troop := w.SpawnMobj(tx, ty, OnFloorZ, MTTroop)
	for i := 0; i < 20; i++ {
		w.Tick(TicCmd{})
	}
	t.Logf("player health after 20 idle tics: %d, imp target set: %v, imp state %s", p.Health, troop.Target != nil, troop.State.Name)
	for i := 0; i < 200 && troop.Health > 0; i++ {
		w.Tick(TicCmd{Attack: true})
	}
	t.Logf("imp health %d, player health %d, ammo %d, kills %d", troop.Health, p.Health, p.Ammo[AmClip], p.KillCount)
	if troop.Health > 0 {
		t.Error("imp survived 200 tics of pistol fire")
	}
}

func TestInterpolate(t *testing.T) {
	path := filepath.Join("..", "..", "data", "DOOM1.WAD")
	if _, err := os.Stat(path); err != nil {
		t.Skip("no IWAD")
	}
	a, _ := wad.Open(path)
	g, _ := gfx.Load(a)
	p := NewPlayer()
	w, _ := NewWorld(a, g, SinglePlayer(DetectMode(a), 1, 1, SkillMedium, p, Flags{}), nil)
	for i := 0; i < 5; i++ {
		w.Tick(TicCmd{Side: 0x28})
	}
	prevX, curX := p.Mo.interp.prevX, p.Mo.X
	if prevX == curX {
		t.Fatal("player did not move")
	}
	restore := w.Interpolate(One / 2)
	mid := p.Mo.X
	restore()
	if want := prevX + (curX-prevX)/2; Abs(mid-want) > 1 {
		t.Errorf("mid = %v, want %v", mid, want)
	}
	if p.Mo.X != curX {
		t.Errorf("restore failed: %v != %v", p.Mo.X, curX)
	}
}

// TestSaveRoundTrip saves mid game, loads, and checks both worlds evolve identically.
func TestSaveRoundTrip(t *testing.T) {
	path := filepath.Join("..", "..", "data", "DOOM1.WAD")
	if _, err := os.Stat(path); err != nil {
		t.Skip("no IWAD")
	}
	a, _ := wad.Open(path)
	g, _ := gfx.Load(a)
	for _, m := range []int{1, 3, 7} {
		p := NewPlayer()
		w, err := NewWorld(a, g, SinglePlayer(DetectMode(a), 1, m, SkillHard, p, Flags{}), nil)
		if err != nil {
			t.Fatal(err)
		}
		w.CheatGod()
		rng := rand.New(rand.NewSource(int64(m)))
		cmds := make([]TicCmd, 1200)
		for i := range cmds {
			if i%15 == 0 {
				cmds[i] = TicCmd{Forward: rng.Intn(0x65) - 0x32, AngleTurn: rng.Intn(2560) - 1280, Attack: rng.Intn(2) == 0, Use: rng.Intn(2) == 0}
			} else {
				cmds[i] = cmds[i-1]
			}
		}
		for _, c := range cmds[:600] {
			w.Tick(c)
		}
		var buf bytes.Buffer
		if err := w.Save(&buf, "test"); err != nil {
			t.Fatal(err)
		}
		saved := buf.Bytes()
		info, err := ReadSaveInfo(bytes.NewReader(saved))
		if err != nil || info.Map != m || info.Description != "test" {
			t.Fatalf("info %+v %v", info, err)
		}
		p2 := NewPlayer()
		w2, err := LoadWorld(bytes.NewReader(saved), a, g, p2, nil)
		if err != nil {
			t.Fatal(err)
		}
		for i, c := range cmds[600:] {
			w.Tick(c)
			w2.Tick(c)
			if w.Player.Mo.X != w2.Player.Mo.X || w.Player.Mo.Y != w2.Player.Mo.Y || w.Player.Health != w2.Player.Health || w.rndIndex != w2.rndIndex {
				t.Fatalf("E1M%d: worlds diverged %d tics after load", m, i)
			}
		}
		var h1, h2 int
		w.Mobjs(func(mo *Mobj) { h1 += int(mo.X>>8) ^ mo.Health })
		w2.Mobjs(func(mo *Mobj) { h2 += int(mo.X>>8) ^ mo.Health })
		if h1 != h2 {
			t.Errorf("E1M%d: mobj state differs after replay", m)
		}
		t.Logf("E1M%d: save %d bytes, identical after 600 tics", m, len(saved))
	}
}

func TestMultiplayer(t *testing.T) {
	path := filepath.Join("..", "..", "data", "DOOM1.WAD")
	if _, err := os.Stat(path); err != nil {
		t.Skip("no IWAD")
	}
	a, _ := wad.Open(path)
	g, _ := gfx.Load(a)
	for _, dm := range []int{0, 1, 2} {
		mk := func() *World {
			cfg := Config{Mode: DetectMode(a), Episode: 1, Map: 1, Skill: SkillHard, NetGame: true, Deathmatch: dm, Console: 1}
			for i := range cfg.Players {
				cfg.Players[i] = NewPlayer()
			}
			w, err := NewWorld(a, g, cfg, nil)
			if err != nil {
				t.Fatal(err)
			}
			return w
		}
		w1, w2 := mk(), mk()
		rng := rand.New(rand.NewSource(int64(dm)))
		var cmds [MaxPlayers]TicCmd
		reborns := 0
		for tic := 0; tic < 4000; tic++ {
			if tic%10 == 0 {
				for i := range cmds {
					cmds[i] = TicCmd{Forward: rng.Intn(0x65) - 0x32, Side: rng.Intn(0x51) - 0x28,
						AngleTurn: rng.Intn(2560) - 1280, Attack: rng.Intn(2) == 0, Use: rng.Intn(3) == 0}
					if rng.Intn(5) == 0 {
						cmds[i].ChangeWeapon, cmds[i].Weapon = true, WeaponType(rng.Intn(4))
					}
				}
			}
			if tic == 1500 {
				w1.PlayerLeft(3)
				w2.PlayerLeft(3)
			}
			for _, p := range w1.Players {
				if p != nil && p.State == PlayerReborn {
					reborns++
				}
			}
			w1.Tick(cmds[:]...)
			w2.Tick(cmds[:]...)
			if w1.Checksum() != w2.Checksum() {
				t.Fatalf("dm %d: desync at tic %d", dm, tic)
			}
			for i := range cmds {
				cmds[i].ChangeWeapon = false
			}
		}
		frags := 0
		for _, p := range w1.Players {
			if p != nil {
				frags += p.TotalFrags()
			}
		}
		t.Logf("deathmatch %d: %d reborns, frag sum %d, player 4 gone: %v", dm, reborns, frags, w1.Players[3] == nil)
	}
}
