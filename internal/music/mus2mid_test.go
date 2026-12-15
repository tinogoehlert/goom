package music

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/tinogoehlert/goom/internal/wad"
)

func TestConvertAll(t *testing.T) {
	path := filepath.Join("..", "..", "data", "DOOM1.WAD")
	if _, err := os.Stat(path); err != nil {
		t.Skip("no IWAD")
	}
	a, err := wad.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	n := 0
	for _, l := range a.Lumps {
		if len(l.Name) > 2 && l.Name[:2] == "D_" {
			m, err := ToMIDI(l.Data)
			if err != nil {
				t.Fatalf("%s: %v", l.Name, err)
			}
			if !IsMIDI(m) {
				t.Fatalf("%s: no MIDI", l.Name)
			}
			if d := os.Getenv("GOOM_SHOT_DIR"); d != "" && l.Name == "D_E1M1" {
				os.WriteFile(filepath.Join(d, "e1m1.mid"), m, 0o644)
			}
			n++
		}
	}
	if n == 0 {
		t.Fatal("no music lumps")
	}
}
