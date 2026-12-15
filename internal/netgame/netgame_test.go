package netgame

import (
	"math/rand"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/tinogoehlert/goom/internal/game"
	"github.com/tinogoehlert/goom/internal/gfx"
	"github.com/tinogoehlert/goom/internal/wad"
)

func TestLockstep(t *testing.T) {
	iwad, _ := filepath.Abs(filepath.Join("..", "..", "data", "DOOM1.WAD"))
	if _, err := os.Stat(iwad); err != nil {
		t.Skip("no IWAD")
	}
	const port = 25029
	settings := Settings{Episode: 1, Map: 1, Skill: game.SkillHard, Deathmatch: 1}
	hostCh := make(chan *Session, 1)
	go func() {
		s, err := Host(HostConfig{Port: port, Players: 3, Name: "host", Files: []string{iwad}, Settings: settings})
		if err != nil {
			t.Error(err)
		}
		hostCh <- s
	}()
	time.Sleep(100 * time.Millisecond)

	type client struct {
		s     *Session
		files []string
	}
	clientCh := make(chan client, 2)
	cache := t.TempDir()
	for i := 0; i < 2; i++ {
		dirs := []string{filepath.Dir(iwad)}
		if i == 1 {
			dirs = nil // this one has to download the IWAD
		}
		go func(dirs []string, cache string) {
			s, files, st, err := Join(JoinConfig{Addr: "127.0.0.1:25029", Name: "c", SearchDirs: dirs, CacheDir: cache})
			if err != nil {
				t.Error(err)
			}
			if st != settings {
				t.Errorf("settings %+v", st)
			}
			clientCh <- client{s, files}
		}(dirs, filepath.Join(cache, string(rune('a'+i))))
	}
	c1, c2 := <-clientCh, <-clientCh
	host := <-hostCh
	if host == nil || c1.s == nil || c2.s == nil {
		t.Fatal("session setup failed")
	}
	for _, c := range []client{c1, c2} {
		if _, err := os.Stat(c.files[0]); err != nil {
			t.Fatalf("client file: %v", err)
		}
	}
	sessions := []*Session{host, c1.s, c2.s}
	for _, s := range sessions {
		s.lossPct = 20
		s.lossRnd = uint32(s.slot + 7)
		defer s.Close()
	}

	a, _ := wad.Open(iwad)
	g, _ := gfx.Load(a)
	worlds := make([]*game.World, len(sessions))
	for i, s := range sessions {
		cfg := game.Config{Mode: game.DetectMode(a), Episode: 1, Map: 1, Skill: settings.Skill, NetGame: true,
			Deathmatch: settings.Deathmatch, Console: s.Slot()}
		for j, in := range s.InGame() {
			if in {
				cfg.Players[j] = game.NewPlayer()
			}
		}
		w, err := game.NewWorld(a, g, cfg, nil)
		if err != nil {
			t.Fatal(err)
		}
		worlds[i] = w
	}

	const tics = 700
	rngs := []*rand.Rand{rand.New(rand.NewSource(1)), rand.New(rand.NewSource(2)), rand.New(rand.NewSource(3))}
	made := make([]int, len(sessions))
	ran := make([]int, len(sessions))
	deadline := time.Now().Add(30 * time.Second)
	for {
		done := true
		for i, s := range sessions {
			// make up to 4 tics ahead of the simulation
			if made[i] < tics && made[i]-ran[i] < 4 {
				r := rngs[i]
				s.SendLocal(made[i], game.TicCmd{Forward: r.Intn(0x65) - 0x32, AngleTurn: r.Intn(2000) - 1000, Attack: r.Intn(3) == 0})
				made[i]++
			}
			s.Poll()
			for {
				b, ok := s.Ready(ran[i])
				if !ok {
					break
				}
				worlds[i].Tick(b.Cmds[:]...)
				s.ReportChecksum(ran[i], worlds[i].Checksum())
				ran[i]++
			}
			if ran[i] < tics {
				done = false
			}
			if err := s.Err(); err != nil {
				t.Fatal(err)
			}
		}
		if done {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("stalled: made %v ran %v", made, ran)
		}
		time.Sleep(time.Millisecond)
	}
	// let the last checksum reports arrive
	for i := 0; i < 50; i++ {
		for _, s := range sessions {
			s.Poll()
		}
		time.Sleep(2 * time.Millisecond)
	}
	// the second client quits; host and first client go on without it
	c2.s.Close()
	sessions, worlds = sessions[:2], worlds[:2]
	leftSeen := 0
	for {
		done := true
		for i, s := range sessions {
			if made[i] < tics+200 && made[i]-ran[i] < 4 {
				s.SendLocal(made[i], game.TicCmd{Forward: 0x19})
				made[i]++
			}
			s.Poll()
			for {
				b, ok := s.Ready(ran[i])
				if !ok {
					break
				}
				for j := 0; j < game.MaxPlayers; j++ {
					if b.Left&(1<<j) != 0 {
						worlds[i].PlayerLeft(j)
						leftSeen++
					}
				}
				worlds[i].Tick(b.Cmds[:]...)
				ran[i]++
			}
			if ran[i] < tics+200 {
				done = false
			}
		}
		if done {
			break
		}
		if time.Now().After(deadline.Add(15 * time.Second)) {
			t.Fatalf("stalled after leave: made %v ran %v", made, ran)
		}
		time.Sleep(time.Millisecond)
	}
	if gone := c2.s.Slot(); leftSeen != 2 || worlds[0].Players[gone] != nil || worlds[1].Players[gone] != nil {
		t.Errorf("leave not applied everywhere: %d", leftSeen)
	}
	for i, w := range worlds {
		if w.Checksum() != worlds[0].Checksum() {
			t.Errorf("world %d differs", i)
		}
	}
	for _, s := range sessions {
		if s.Desync() >= 0 {
			t.Errorf("desync reported at %d", s.Desync())
		}
	}
	t.Logf("%d tics with 3 players and 200 after one left, 20%% packet loss, no desync", tics)
}
