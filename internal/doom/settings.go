package doom

import (
	"encoding/json"
	"math"
	"os"
	"path/filepath"
)

type settings struct {
	MouseSens   int  `json:"mouse_sensitivity"`
	SfxVolume   int  `json:"sfx_volume"`
	MusicVolume int  `json:"music_volume"`
	Messages    bool `json:"messages"`
	AlwaysRun   bool `json:"always_run"`
	Fullscreen  bool `json:"fullscreen"`
	Gamma       int  `json:"gamma"`
}

var defaultSettings = settings{MouseSens: 5, SfxVolume: 12, MusicVolume: 10, Messages: true}

func settingsPath() string {
	base, err := os.UserConfigDir()
	if err != nil {
		base = "."
	}
	return filepath.Join(base, "goom", "settings.json")
}

// loadSettings falls back to the defaults for a missing or broken file.
func loadSettings(path string) settings {
	s := defaultSettings
	if b, err := os.ReadFile(path); err == nil {
		json.Unmarshal(b, &s)
	}
	s.MouseSens = min(max(s.MouseSens, 0), 9)
	s.SfxVolume = min(max(s.SfxVolume, 0), 15)
	s.MusicVolume = min(max(s.MusicVolume, 0), 15)
	s.Gamma = min(max(s.Gamma, 0), gammaLevels-1)
	return s
}

func (s settings) save(path string) error {
	b, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, append(b, '\n'), 0o644)
}

const gammaLevels = 5

// gammaTable brightens dark tones; level 0 is off.
var gammaTable = func() (t [gammaLevels][256]byte) {
	for l := range gammaLevels {
		exp := 1 / (1 + 0.25*float64(l))
		for i := range 256 {
			t[l][i] = byte(math.Round(255 * math.Pow(float64(i)/255, exp)))
		}
	}
	return t
}()

var gammaMessages = [gammaLevels]string{
	"Gamma correction OFF",
	"Gamma correction level 1",
	"Gamma correction level 2",
	"Gamma correction level 3",
	"Gamma correction level 4",
}

func gammaCorrect(pal *[256][3]byte, level int) *[256][3]byte {
	if level == 0 {
		return pal
	}
	out := *pal
	for i := range out {
		for c := range 3 {
			out[i][c] = gammaTable[level][out[i][c]]
		}
	}
	return &out
}
