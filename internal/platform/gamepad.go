package platform

import "github.com/veandco/go-sdl2/sdl"

// Gamepad buttons are keys; triggers count as pressed half way.
const (
	KeyPadA Key = iota + 0x200
	KeyPadB
	KeyPadX
	KeyPadY
	KeyPadBack
	KeyPadStart
	KeyPadLB
	KeyPadRB
	KeyPadLT
	KeyPadRT
	KeyPadLStick
	KeyPadRStick
	KeyPadUp
	KeyPadDown
	KeyPadLeft
	KeyPadRight
)

// Pad holds the sticks, -1..1 without dead zone. Y points down.
type Pad struct {
	LX, LY, RX, RY float64
}

const (
	padDeadZone      = 0.18
	padTriggerThresh = 16384
)

var padButtons = map[uint8]Key{
	sdl.CONTROLLER_BUTTON_A: KeyPadA, sdl.CONTROLLER_BUTTON_B: KeyPadB,
	sdl.CONTROLLER_BUTTON_X: KeyPadX, sdl.CONTROLLER_BUTTON_Y: KeyPadY,
	sdl.CONTROLLER_BUTTON_BACK: KeyPadBack, sdl.CONTROLLER_BUTTON_START: KeyPadStart,
	sdl.CONTROLLER_BUTTON_LEFTSHOULDER: KeyPadLB, sdl.CONTROLLER_BUTTON_RIGHTSHOULDER: KeyPadRB,
	sdl.CONTROLLER_BUTTON_LEFTSTICK: KeyPadLStick, sdl.CONTROLLER_BUTTON_RIGHTSTICK: KeyPadRStick,
	sdl.CONTROLLER_BUTTON_DPAD_UP: KeyPadUp, sdl.CONTROLLER_BUTTON_DPAD_DOWN: KeyPadDown,
	sdl.CONTROLLER_BUTTON_DPAD_LEFT: KeyPadLeft, sdl.CONTROLLER_BUTTON_DPAD_RIGHT: KeyPadRight,
}

type gamepads struct {
	open     map[sdl.JoystickID]*sdl.GameController
	axes     map[sdl.JoystickID]*[6]int16
	triggers map[sdl.JoystickID]*[2]bool
}

func (g *gamepads) init() {
	g.open = map[sdl.JoystickID]*sdl.GameController{}
	g.axes = map[sdl.JoystickID]*[6]int16{}
	g.triggers = map[sdl.JoystickID]*[2]bool{}
}

func (g *gamepads) add(index int) {
	if !sdl.IsGameController(index) {
		return
	}
	c := sdl.GameControllerOpen(index)
	if c == nil {
		return
	}
	id := c.Joystick().InstanceID()
	g.open[id] = c
	g.axes[id] = &[6]int16{}
	g.triggers[id] = &[2]bool{}
}

func (g *gamepads) remove(id sdl.JoystickID) {
	if c, ok := g.open[id]; ok {
		c.Close()
		delete(g.open, id)
		delete(g.axes, id)
		delete(g.triggers, id)
	}
}

func (g *gamepads) closeAll() {
	for id := range g.open {
		g.remove(id)
	}
}

// axis turns trigger motion into key events.
func (g *gamepads) axis(e *sdl.ControllerAxisEvent, fn func(Event)) {
	a := g.axes[e.Which]
	if a == nil || int(e.Axis) >= len(a) {
		return
	}
	a[e.Axis] = e.Value
	if e.Axis == sdl.CONTROLLER_AXIS_TRIGGERLEFT || e.Axis == sdl.CONTROLLER_AXIS_TRIGGERRIGHT {
		i, k := 0, KeyPadLT
		if e.Axis == sdl.CONTROLLER_AXIS_TRIGGERRIGHT {
			i, k = 1, KeyPadRT
		}
		down := e.Value > padTriggerThresh
		t := g.triggers[e.Which]
		if down != t[i] {
			t[i] = down
			if down {
				fn(Event{Type: EvKeyDown, Key: k})
			} else {
				fn(Event{Type: EvKeyUp, Key: k})
			}
		}
	}
}

func deadZone(v int16) float64 {
	f := float64(v) / 32767
	switch {
	case f > padDeadZone:
		return min((f-padDeadZone)/(1-padDeadZone), 1)
	case f < -padDeadZone:
		return max((f+padDeadZone)/(1-padDeadZone), -1)
	}
	return 0
}

// Pad combines all gamepads.
func (p *Platform) Pad() Pad {
	var pad Pad
	for _, a := range p.pads.axes {
		pad.LX += deadZone(a[sdl.CONTROLLER_AXIS_LEFTX])
		pad.LY += deadZone(a[sdl.CONTROLLER_AXIS_LEFTY])
		pad.RX += deadZone(a[sdl.CONTROLLER_AXIS_RIGHTX])
		pad.RY += deadZone(a[sdl.CONTROLLER_AXIS_RIGHTY])
	}
	pad.LX, pad.LY = max(min(pad.LX, 1), -1), max(min(pad.LY, 1), -1)
	pad.RX, pad.RY = max(min(pad.RX, 1), -1), max(min(pad.RY, 1), -1)
	return pad
}
