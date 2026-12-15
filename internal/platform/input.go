package platform

import "github.com/veandco/go-sdl2/sdl"

// Key is a key or mouse button. Printable keys are lower case ASCII.
type Key int

const (
	KeyNone Key = iota + 0x100
	KeyUp
	KeyDown
	KeyLeft
	KeyRight
	KeyEnter
	KeyEscape
	KeyTab
	KeyBackspace
	KeyShift
	KeyCtrl
	KeyAlt
	KeyPause
	KeyF1
	KeyF2
	KeyF3
	KeyF4
	KeyF5
	KeyF6
	KeyF7
	KeyF8
	KeyF9
	KeyF10
	KeyF11
	KeyF12
	KeyMouse1
	KeyMouse2
	KeyMouse3
	KeyWheelUp
	KeyWheelDown
)

type EventType int

const (
	EvKeyDown EventType = iota
	EvKeyUp
	EvMouseMove
	EvQuit
	EvFocusLost
)

type Event struct {
	Type   EventType
	Key    Key
	Char   rune // text input for key downs, 0 if none
	DX, DY int  // mouse motion
}

var keyMap = map[sdl.Keycode]Key{
	sdl.K_UP: KeyUp, sdl.K_DOWN: KeyDown, sdl.K_LEFT: KeyLeft, sdl.K_RIGHT: KeyRight,
	sdl.K_RETURN: KeyEnter, sdl.K_KP_ENTER: KeyEnter, sdl.K_ESCAPE: KeyEscape, sdl.K_TAB: KeyTab,
	sdl.K_BACKSPACE: KeyBackspace, sdl.K_LSHIFT: KeyShift, sdl.K_RSHIFT: KeyShift,
	sdl.K_LCTRL: KeyCtrl, sdl.K_RCTRL: KeyCtrl, sdl.K_LALT: KeyAlt, sdl.K_RALT: KeyAlt,
	sdl.K_LGUI: KeyCtrl, sdl.K_PAUSE: KeyPause,
	sdl.K_F1: KeyF1, sdl.K_F2: KeyF2, sdl.K_F3: KeyF3, sdl.K_F4: KeyF4, sdl.K_F5: KeyF5, sdl.K_F6: KeyF6,
	sdl.K_F7: KeyF7, sdl.K_F8: KeyF8, sdl.K_F9: KeyF9, sdl.K_F10: KeyF10, sdl.K_F11: KeyF11, sdl.K_F12: KeyF12,
}

func translateKey(k sdl.Keycode) Key {
	if m, ok := keyMap[k]; ok {
		return m
	}
	if k >= 32 && k < 127 {
		return Key(k)
	}
	return KeyNone
}

func (p *Platform) PollEvents(fn func(Event)) {
	for e := sdl.PollEvent(); e != nil; e = sdl.PollEvent() {
		switch e := e.(type) {
		case *sdl.QuitEvent:
			fn(Event{Type: EvQuit})
		case *sdl.KeyboardEvent:
			k := translateKey(e.Keysym.Sym)
			if k == KeyNone {
				continue
			}
			if e.Type == sdl.KEYDOWN {
				if k == KeyEnter && e.Keysym.Mod&sdl.KMOD_ALT != 0 {
					p.ToggleFullscreen()
					continue
				}
				ev := Event{Type: EvKeyDown, Key: k}
				if k < 127 {
					ev.Char = rune(k)
					if e.Keysym.Mod&sdl.KMOD_SHIFT != 0 && k >= 'a' && k <= 'z' {
						ev.Char -= 32
					}
				}
				fn(ev)
			} else {
				fn(Event{Type: EvKeyUp, Key: k})
			}
		case *sdl.MouseButtonEvent:
			var k Key
			switch e.Button {
			case sdl.BUTTON_LEFT:
				k = KeyMouse1
			case sdl.BUTTON_RIGHT:
				k = KeyMouse2
			case sdl.BUTTON_MIDDLE:
				k = KeyMouse3
			default:
				continue
			}
			t := EvKeyUp
			if e.Type == sdl.MOUSEBUTTONDOWN {
				t = EvKeyDown
			}
			fn(Event{Type: t, Key: k})
		case *sdl.MouseWheelEvent:
			k := KeyWheelUp
			if e.Y < 0 {
				k = KeyWheelDown
			} else if e.Y == 0 {
				continue
			}
			fn(Event{Type: EvKeyDown, Key: k})
		case *sdl.MouseMotionEvent:
			if p.grab {
				fn(Event{Type: EvMouseMove, DX: int(e.XRel), DY: int(e.YRel)})
			}
		case *sdl.ControllerDeviceEvent:
			switch e.Type {
			case sdl.CONTROLLERDEVICEADDED:
				p.pads.add(int(e.Which))
			case sdl.CONTROLLERDEVICEREMOVED:
				p.pads.remove(e.Which)
			}
		case *sdl.ControllerButtonEvent:
			k, ok := padButtons[e.Button]
			if !ok {
				continue
			}
			t := EvKeyUp
			if e.Type == sdl.CONTROLLERBUTTONDOWN {
				t = EvKeyDown
			}
			fn(Event{Type: t, Key: k})
		case *sdl.ControllerAxisEvent:
			p.pads.axis(e, fn)
		case *sdl.WindowEvent:
			if e.Event == sdl.WINDOWEVENT_FOCUS_LOST {
				fn(Event{Type: EvFocusLost})
			}
		}
	}
}
