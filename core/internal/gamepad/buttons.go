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
	btnTL2    = 0x138
	btnTR2    = 0x139
	btnSelect = 0x13a
	btnStart  = 0x13b
	btnThumbR = 0x13e
	btnUp     = 0x220
	btnDown   = 0x221
	btnLeft   = 0x222
	btnRight  = 0x223
	absX      = 0x00
	absY      = 0x01
	absZ      = 0x02
	absRX     = 0x03
	absRZ     = 0x05
	absGas    = 0x09
	absBrake  = 0x0a
	absHatX   = 0x10
	absHatY   = 0x11
	axisCount = 0x40

	// Worn sticks rest well away from the middle, so a push has to be a clear one.
	stickPress   = 0.7
	stickRelease = 0.55
	stickCentred = 0.35
	// How much further the other axis must go before a held stick changes direction.
	stickTurn = 0.2

	repeating = "play"

	triggerPress   = 0.5
	triggerRelease = 0.3
)

const (
	LayoutXbox        = "xbox"
	LayoutPlayStation = "playstation"
	LayoutNintendo    = "nintendo"

	vendorMicrosoft = "045e"
	vendorSony      = "054c"
	vendorNintendo  = "057e"
	vendorValve     = "28de"

	productSteamVirtual = "11ff"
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
		btnThumbR: "search",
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

func (a axis) exists() bool { return a.high > a.low }

// trigger is pressed by its axis, its button, or both, depending on the pad.
type trigger struct {
	action         string
	axis, button   uint16
	pulled, pushed bool
}

func (t *trigger) pull(at float64) {
	threshold := triggerPress
	if t.pulled {
		threshold = triggerRelease
	}
	t.pulled = (at+1)/2 >= threshold
}

func (t *trigger) down() bool { return t.pulled || t.pushed }

// triggersOf finds the axes of the triggers. Some pads have the right stick where others have these.
func triggersOf(axes map[uint16]axis) []*trigger {
	left := &trigger{action: "previousGroup", button: btnTL2}
	right := &trigger{action: "nextGroup", button: btnTR2}
	switch {
	case axes[absBrake].exists() && axes[absGas].exists():
		left.axis, right.axis = absBrake, absGas
	case axes[absRX].exists() && axes[absZ].exists() && axes[absRZ].exists():
		left.axis, right.axis = absZ, absRZ
	}
	return []*trigger{left, right}
}

// mapper turns raw input events into actions. The D-pad and the stick are both directions.
type mapper struct {
	actions  map[uint16]string
	axes     map[uint16]axis
	triggers []*trigger

	stickX, stickY float64
	// A stick counts once it has been seen in the middle: one that is stuck or leant on never starts.
	stickReady bool
	hatX, hatY float64
	dpad       map[uint16]bool
	held       string
	// The button that deletes on the on-screen keyboard, which repeats like a direction.
	deleting bool
	dropped  bool
	pressed  []string
}

func newMapper(actions map[uint16]string, axes map[uint16]axis) *mapper {
	m := &mapper{actions: actions, axes: axes, triggers: triggersOf(axes), dpad: map[uint16]bool{}}
	for _, t := range m.triggers {
		if t.axis != 0 {
			t.pull(axes[t.axis].scale(axes[t.axis].start))
		}
	}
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
	m.deleting = false
	m.pressed = nil
	clear(m.dpad)
	for _, t := range m.triggers {
		t.pushed = false
	}
}

func (m *mapper) key(code uint16, value int32) {
	switch code {
	case btnUp, btnDown, btnLeft, btnRight:
		m.dpad[code] = value != 0
		return
	}
	for _, t := range m.triggers {
		if code == t.button {
			m.squeeze(t, func() { t.pushed = value != 0 })
			return
		}
	}
	action := m.actions[code]
	if action == repeating {
		m.deleting = value != 0
	}
	if action != "" && value == 1 {
		m.pressed = append(m.pressed, action)
	}
}

func (m *mapper) squeeze(t *trigger, change func()) {
	before := t.down()
	change()
	if t.down() && !before {
		m.pressed = append(m.pressed, t.action)
	}
}

func (m *mapper) move(code uint16, value int32) {
	at := m.axes[code].scale(value)
	for _, t := range m.triggers {
		if t.axis != 0 && code == t.axis {
			m.squeeze(t, func() { t.pull(at) })
			return
		}
	}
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
	if next == "" && m.deleting {
		next = repeating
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

// dropStick ignores the stick until it has been in the middle again. False when something else is held.
func (m *mapper) dropStick() bool {
	if m.dpadDirection() != "" || m.held == repeating {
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
