package gamepad

import "math"

const (
	evSyn = 0x00
	evKey = 0x01
	evAbs = 0x03

	synReport  = 0
	synDropped = 3

	btnSouth  = 0x130
	btnEast   = 0x131
	btnNorth  = 0x133
	btnWest   = 0x134
	btnTL     = 0x136
	btnTR     = 0x137
	btnSelect = 0x13a
	btnStart  = 0x13b
	btnUp     = 0x220
	btnDown   = 0x221
	btnLeft   = 0x222
	btnRight  = 0x223
	absX      = 0x00
	absY      = 0x01
	absHatX   = 0x10
	absHatY   = 0x11
	axisCount = 0x40

	// Worn sticks rest well away from the middle, so a push has to be a clear one.
	stickPress   = 0.7
	stickRelease = 0.55
	stickCentred = 0.35
	// How much further the other axis must go before a held stick changes direction.
	stickTurn = 0.2
)

const (
	LayoutXbox        = "xbox"
	LayoutPlayStation = "playstation"
	LayoutNintendo    = "nintendo"

	vendorMicrosoft = "045e"
	vendorSony      = "054c"
	vendorNintendo  = "057e"
	vendorValve     = "28de"
)

func layoutOf(vendor string) string {
	switch vendor {
	case vendorSony:
		return LayoutPlayStation
	case vendorNintendo:
		return LayoutNintendo
	}
	return LayoutXbox
}

// actionsOf says what each button does. Accept is the button marked A or a cross.
func actionsOf(layout, vendor, driver string) map[uint16]string {
	actions := map[uint16]string{
		btnSouth:  "accept",
		btnEast:   "back",
		btnWest:   "play",
		btnNorth:  "menu",
		btnTL:     "previous",
		btnTR:     "next",
		btnStart:  "settings",
		btnSelect: "more",
	}
	if layout == LayoutNintendo {
		actions[btnSouth], actions[btnEast] = actions[btnEast], actions[btnSouth]
	}
	// The kernel calls these pads' left button "north" and their top one "west".
	if driver == "xpad" || vendor == vendorMicrosoft || vendor == vendorValve {
		actions[btnWest], actions[btnNorth] = actions[btnNorth], actions[btnWest]
	}
	return actions
}

type axis struct{ low, high, start int32 }

func (a axis) scale(value int32) float64 {
	if a.high <= a.low {
		return 0
	}
	return 2*float64(value-a.low)/float64(a.high-a.low) - 1
}

// mapper turns raw input events into actions. The D-pad and the stick are both directions.
type mapper struct {
	actions map[uint16]string
	axes    map[uint16]axis

	stickX, stickY float64
	// A stick counts once it has been seen in the middle: one that is stuck or leant on never starts.
	stickReady bool
	hatX, hatY float64
	dpad       map[uint16]bool
	held       string
	dropped    bool
	pressed    []string
}

func newMapper(actions map[uint16]string, axes map[uint16]axis) *mapper {
	m := &mapper{actions: actions, axes: axes, dpad: map[uint16]bool{}}
	m.move(absX, axes[absX].start)
	m.move(absY, axes[absY].start)
	m.stickReady = m.centred()
	return m
}

// feed takes one event, and at the end of a report returns the actions it amounts to.
func (m *mapper) feed(kind, code uint16, value int32) []string {
	if kind == evSyn && code == synDropped {
		m.reset()
		m.dropped = true
		return nil
	}
	if m.dropped {
		m.dropped = kind != evSyn || code != synReport
		return nil
	}
	switch kind {
	case evKey:
		m.key(code, value)
	case evAbs:
		m.move(code, value)
	case evSyn:
		if code == synReport {
			return m.report()
		}
	}
	return nil
}

func (m *mapper) reset() {
	m.stickReady = false
	m.hatX, m.hatY = 0, 0
	m.held = ""
	m.pressed = nil
	clear(m.dpad)
}

func (m *mapper) key(code uint16, value int32) {
	switch code {
	case btnUp, btnDown, btnLeft, btnRight:
		m.dpad[code] = value != 0
		return
	}
	if action := m.actions[code]; action != "" && value == 1 {
		m.pressed = append(m.pressed, action)
	}
}

func (m *mapper) move(code uint16, value int32) {
	at := m.axes[code].scale(value)
	switch code {
	case absX:
		m.stickX = at
	case absY:
		m.stickY = at
	case absHatX:
		m.hatX = at
	case absHatY:
		m.hatY = at
	}
}

func (m *mapper) report() []string {
	out := m.pressed
	m.pressed = nil
	next := m.direction()
	if next != m.held && next != "" {
		out = append(out, next)
	}
	m.held = next
	return out
}

func (m *mapper) direction() string {
	if d := m.dpadDirection(); d != "" {
		return d
	}
	if !m.stickReady {
		m.stickReady = m.centred()
		return ""
	}
	threshold := stickPress
	if m.held != "" {
		threshold = stickRelease
	}
	return towards(m.stickX, m.stickY, threshold, m.held)
}

func (m *mapper) dpadDirection() string {
	x := m.hatX + side(m.dpad[btnRight]) - side(m.dpad[btnLeft])
	y := m.hatY + side(m.dpad[btnDown]) - side(m.dpad[btnUp])
	return towards(x, y, 0.5, m.held)
}

// dropStick ignores the stick until it has been in the middle again. False when the D-pad is what is held.
func (m *mapper) dropStick() bool {
	if m.dpadDirection() != "" {
		return false
	}
	m.stickReady, m.held = false, ""
	return true
}

func (m *mapper) centred() bool { return math.Hypot(m.stickX, m.stickY) < stickCentred }

func side(pressed bool) float64 {
	if pressed {
		return 1
	}
	return 0
}

func towards(x, y, threshold float64, held string) string {
	across, down := math.Abs(x), math.Abs(y)
	if max(across, down) < threshold {
		return ""
	}
	sideways := across > down
	switch held {
	case "left", "right":
		sideways = across >= threshold && down < across+stickTurn
	case "up", "down":
		sideways = down < threshold || across > down+stickTurn
	}
	switch {
	case sideways && x < 0:
		return "left"
	case sideways:
		return "right"
	case y < 0:
		return "up"
	default:
		return "down"
	}
}
