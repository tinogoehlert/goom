// Package platform is the SDL2 layer: window, input and audio.
package platform

import (
	"fmt"
	"image"
	"os"
	"unsafe"

	"github.com/veandco/go-sdl2/mix"
	"github.com/veandco/go-sdl2/sdl"
)

type Config struct {
	Title      string
	Width      int // size of the frame buffer
	Height     int
	Scale      int // initial window scale
	Fullscreen bool
	NoSound    bool
	NoMusic    bool
	SoundFont  string // SoundFont (.sf2/.sf3/.dls) for MIDI music, empty to search
}

var soundFontCandidates = []string{
	// FluidSynth reads DLS after a harmless "Not a SoundFont file" error
	"/System/Library/Components/CoreAudio.component/Contents/Resources/gs_instruments.dls",
	"/usr/share/soundfonts/default.sf2",
	"/usr/share/soundfonts/FluidR3_GM.sf2",
	"/usr/share/sounds/sf2/FluidR3_GM.sf2",
	"/usr/share/sounds/sf2/default-GM.sf2",
	"/opt/homebrew/share/fluid-synth/sf2/VintageDreamsWaves-v2.sf2",
	"/usr/local/share/fluid-synth/sf2/VintageDreamsWaves-v2.sf2",
}

func findSoundFont(explicit string) string {
	if explicit != "" {
		return explicit
	}
	if env := os.Getenv("SDL_SOUNDFONTS"); env != "" {
		return env
	}
	for _, p := range soundFontCandidates {
		if _, err := os.Stat(p); err == nil {
			return p
		}
	}
	return ""
}

type Platform struct {
	win      *sdl.Window
	ren      *sdl.Renderer
	tex      *sdl.Texture
	w, h     int
	rgba     []byte
	grab     bool
	audio    bool
	noMusic  bool
	chunks   map[string]*mix.Chunk
	music    *mix.Music
	musicMem []byte
	sfxVol   int
	pads     gamepads
}

const NumChannels = 16

func New(cfg Config) (*Platform, error) {
	if err := sdl.Init(sdl.INIT_VIDEO | sdl.INIT_AUDIO | sdl.INIT_EVENTS | sdl.INIT_GAMECONTROLLER); err != nil {
		return nil, fmt.Errorf("sdl init: %w", err)
	}
	if cfg.Scale < 1 {
		cfg.Scale = 1
	}
	// Doom pixels are not square: 320x200 fills 4:3
	outW, outH := int32(cfg.Width), int32(cfg.Height*6/5)
	flags := uint32(sdl.WINDOW_RESIZABLE | sdl.WINDOW_ALLOW_HIGHDPI)
	if cfg.Fullscreen {
		flags |= sdl.WINDOW_FULLSCREEN_DESKTOP
	}
	win, err := sdl.CreateWindow(cfg.Title, sdl.WINDOWPOS_CENTERED, sdl.WINDOWPOS_CENTERED,
		outW*int32(cfg.Scale), outH*int32(cfg.Scale), flags)
	if err != nil {
		return nil, fmt.Errorf("create window: %w", err)
	}
	ren, err := sdl.CreateRenderer(win, -1, sdl.RENDERER_ACCELERATED|sdl.RENDERER_PRESENTVSYNC)
	if err != nil {
		if ren, err = sdl.CreateRenderer(win, -1, sdl.RENDERER_SOFTWARE); err != nil {
			return nil, fmt.Errorf("create renderer: %w", err)
		}
	}
	sdl.SetHint(sdl.HINT_RENDER_SCALE_QUALITY, "0")
	p := &Platform{win: win, ren: ren, chunks: map[string]*mix.Chunk{}, noMusic: cfg.NoMusic, sfxVol: 15}
	if err := p.Resize(cfg.Width, cfg.Height); err != nil {
		return nil, err
	}
	p.pads.init()
	if !cfg.NoSound {
		if err := mix.OpenAudio(44100, mix.DEFAULT_FORMAT, 2, 1024); err == nil {
			p.audio = true
			mix.AllocateChannels(NumChannels)
			// FluidSynth stays silent without a SoundFont
			if sf := findSoundFont(cfg.SoundFont); sf != "" {
				mix.SetSoundFonts(sf)
			} else if !cfg.NoMusic {
				fmt.Fprintln(os.Stderr, "goom: no SoundFont found, music may be silent (use -soundfont)")
			}
		}
	}
	return p, nil
}

func (p *Platform) Close() {
	p.pads.closeAll()
	if p.audio {
		mix.HaltMusic()
		if p.music != nil {
			p.music.Free()
		}
		for _, c := range p.chunks {
			c.Free()
		}
		mix.CloseAudio()
	}
	p.tex.Destroy()
	p.ren.Destroy()
	p.win.Destroy()
	sdl.Quit()
}

// Resize changes the size of the frames given to Present.
func (p *Platform) Resize(w, h int) error {
	tex, err := p.ren.CreateTexture(sdl.PIXELFORMAT_ABGR8888, sdl.TEXTUREACCESS_STREAMING, int32(w), int32(h))
	if err != nil {
		return fmt.Errorf("create texture: %w", err)
	}
	if p.tex != nil {
		p.tex.Destroy()
	}
	p.tex, p.w, p.h = tex, w, h
	p.rgba = make([]byte, w*h*4)
	p.ren.SetLogicalSize(int32(w), int32(h*6/5)) // Doom pixels are 1.2 times as tall as wide
	return nil
}

// OutputSize is the size of the window or screen in pixels.
func (p *Platform) OutputSize() (int, int) {
	w, h, err := p.ren.GetOutputSize()
	if err != nil {
		return 0, 0
	}
	return int(w), int(h)
}

func (p *Platform) Present(screen []byte, pal *[256][3]byte) {
	px := p.rgba
	for i, c := range screen {
		rgb := &pal[c]
		j := i * 4
		px[j], px[j+1], px[j+2], px[j+3] = rgb[0], rgb[1], rgb[2], 255
	}
	p.tex.Update(nil, unsafe.Pointer(&px[0]), p.w*4)
	p.ren.SetDrawColor(0, 0, 0, 255)
	p.ren.Clear()
	p.ren.Copy(p.tex, nil, nil)
	p.ren.Present()
}

func (p *Platform) SetMouseGrab(on bool) {
	if p.grab == on {
		return
	}
	p.grab = on
	sdl.SetRelativeMouseMode(on)
}

func (p *Platform) Fullscreen() bool {
	return p.win.GetFlags()&sdl.WINDOW_FULLSCREEN_DESKTOP != 0
}

func (p *Platform) SetFullscreen(on bool) {
	var flags uint32
	if on {
		flags = sdl.WINDOW_FULLSCREEN_DESKTOP
	}
	p.win.SetFullscreen(flags)
}

func (p *Platform) SetIcon(img *image.NRGBA) {
	b := img.Bounds()
	s, err := sdl.CreateRGBSurfaceWithFormatFrom(unsafe.Pointer(&img.Pix[0]), int32(b.Dx()), int32(b.Dy()),
		32, int32(img.Stride), sdl.PIXELFORMAT_ABGR8888)
	if err != nil {
		return
	}
	p.win.SetIcon(s)
	s.Free()
}

func (p *Platform) ToggleFullscreen() { p.SetFullscreen(!p.Fullscreen()) }

func Ticks() uint64 { return sdl.GetTicks64() }

func Delay(ms uint32) { sdl.Delay(ms) }
