package game

import (
	"math"
	"os"
	"path/filepath"
	"testing"

	. "github.com/tinogoehlert/goom/internal/fixed"
	"github.com/tinogoehlert/goom/internal/gfx"
	"github.com/tinogoehlert/goom/internal/wad"
)

// TestWallSlide runs into every long angled wall of E1 at several angles.
// Vanilla stopped dead on some of them; sliding must not stall or stutter.
func TestWallSlide(t *testing.T) {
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
	var tics, stuck, jerks int
	var speed float64
	for m := 1; m <= 9; m++ {
		newWorld := func() (*World, *Player) {
			p := NewPlayer()
			w, err := NewWorld(a, g, SinglePlayer(DetectMode(a), 1, m, SkillMedium, p, Flags{NoMonsters: true}), nil)
			if err != nil {
				t.Fatal(err)
			}
			// decorations next to walls block legitimately
			var solid []*Mobj
			w.Mobjs(func(o *Mobj) {
				if o.Player == nil && o.Flags&MFSolid != 0 {
					solid = append(solid, o)
				}
			})
			for _, o := range solid {
				w.removeMobj(o)
			}
			return w, p
		}
		w, _ := newWorld()
		for li := range w.Level.Lines {
			l := &w.Level.Lines[li]
			if l.BackSector != nil || l.SlopeType == stHorizontal || l.SlopeType == stVertical {
				continue
			}
			dx, dy := l.Dx.Float(), l.Dy.Float()
			length := math.Hypot(dx, dy)
			if length < 160 {
				continue
			}
			ux, uy := dx/length, dy/length
			nx, ny := uy, -ux // front side
			for _, deg := range []float64{20, 40, 60, 75} {
				for _, dir := range []float64{-1, 1} {
					w, p := newWorld()
					l := &w.Level.Lines[li]
					mo := p.Mo
					x0, y0 := l.V1.X.Float(), l.V1.Y.Float()
					if !w.teleportMove(mo, Float(x0+dx/2+nx*24), Float(y0+dy/2+ny*24)) || mo.Subsector.Sector != l.FrontSector {
						continue
					}
					mo.Z = mo.FloorZ
					mo.Angle = FromDegrees(math.Atan2(-ny, -nx)*180/math.Pi + dir*deg)
					ideal := 16.6 * math.Sin(deg*math.Pi/180)
					prev := 0.0
					for tic := 0; tic < 30; tic++ {
						ox, oy := mo.X.Float(), mo.Y.Float()
						w.Tick(TicCmd{Forward: ForwardMove[1]})
						along := math.Abs((mo.X.Float()-ox)*ux + (mo.Y.Float()-oy)*uy)
						dist := (mo.X.Float()-x0)*nx + (mo.Y.Float()-y0)*ny
						pos := (mo.X.Float()-x0)*ux + (mo.Y.Float()-y0)*uy
						if tic < 10 || dist > mo.Radius.Float()+2 || pos < 40 || pos > length-40 {
							continue
						}
						tics++
						speed += along / ideal
						if along < 1 {
							stuck++
						}
						if prev > 2 && along < prev/2 {
							jerks++
						}
						prev = along
					}
				}
			}
		}
	}
	speed /= float64(tics)
	t.Logf("%d tics at walls: %d stuck, %d jerks, speed %.0f%% of ideal", tics, stuck, jerks, 100*speed)
	if tics < 1000 {
		t.Fatalf("only %d tics at walls", tics)
	}
	if stuck > tics/200 || jerks > tics/200 {
		t.Errorf("sliding stalls: %d stuck, %d jerks", stuck, jerks)
	}
	if speed < 0.8 {
		t.Errorf("sliding too slow: %.0f%% of ideal", 100*speed)
	}
}
