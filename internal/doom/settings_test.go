package doom

import (
	"os"
	"path/filepath"
	"testing"
)

func TestSettings(t *testing.T) {
	path := filepath.Join(t.TempDir(), "goom", "settings.json")
	if s := loadSettings(path); s != defaultSettings {
		t.Fatalf("missing file: got %+v", s)
	}
	want := settings{MouseSens: 7, SfxVolume: 3, MusicVolume: 0, AlwaysRun: true, Fullscreen: true, Gamma: 2}
	if err := want.save(path); err != nil {
		t.Fatal(err)
	}
	if s := loadSettings(path); s != want {
		t.Fatalf("got %+v, want %+v", s, want)
	}
	os.WriteFile(path, []byte(`{"sfx_volume": 99, "gamma": -3}`), 0o644)
	if s := loadSettings(path); s.SfxVolume != 15 || s.Gamma != 0 || s.MouseSens != defaultSettings.MouseSens {
		t.Fatalf("not clamped: %+v", s)
	}
}

func TestGamma(t *testing.T) {
	for l := range gammaLevels {
		g := gammaTable[l]
		if g[0] != 0 || g[255] != 255 {
			t.Fatalf("level %d: ends %d %d", l, g[0], g[255])
		}
		if l > 0 && g[64] <= gammaTable[l-1][64] {
			t.Fatalf("level %d not brighter", l)
		}
	}
}
