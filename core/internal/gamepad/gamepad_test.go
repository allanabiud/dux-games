package gamepad

import (
	"encoding/binary"
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func stickMapper(startX int32) *mapper {
	axes := map[uint16]axis{
		absX: {-32768, 32767, startX}, absY: {-32768, 32767, 0},
		absHatX: {-1, 1, 0}, absHatY: {-1, 1, 0},
	}
	return newMapper(actionsOf(LayoutXbox, vendorMicrosoft, "xpad"), axes)
}

func at(m *mapper, code uint16, value int32) []string {
	m.feed(evAbs, code, value)
	return m.feed(evSyn, synReport, 0)
}

func TestStickNeedsAClearPush(t *testing.T) {
	m := stickMapper(0)
	assert.Empty(t, at(m, absX, -12000), "drift")
	assert.Equal(t, []string{"left"}, at(m, absX, -30000))
	assert.Empty(t, at(m, absX, -29000), "still held")
	assert.Empty(t, at(m, absY, 31000), "a diagonal keeps the direction")
	assert.Empty(t, at(m, absY, 0))
	assert.Empty(t, at(m, absX, -16000), "released, though not centred")
	assert.Empty(t, m.held)
	assert.Equal(t, []string{"down"}, at(m, absY, 32767))
}

func TestStuckStickIsIgnoredUntilCentred(t *testing.T) {
	m := stickMapper(-29844)
	assert.Empty(t, at(m, absX, -29700))
	assert.Empty(t, at(m, absX, -32768))
	assert.Equal(t, []string{"right"}, at(m, absHatX, 1), "the D-pad works meanwhile")
	at(m, absHatX, 0)
	assert.Empty(t, at(m, absX, 0))
	assert.Equal(t, []string{"left"}, at(m, absX, -32768))
}

func TestStickThatGetsStuckIsDropped(t *testing.T) {
	m := stickMapper(0)
	assert.Equal(t, []string{"left"}, at(m, absX, -30000))
	assert.True(t, m.dropStick())
	assert.Empty(t, at(m, absX, -29500))
	assert.Equal(t, []string{"right"}, at(m, absHatX, 1), "the D-pad works meanwhile")
	assert.False(t, m.dropStick(), "holding the D-pad has no limit")
	at(m, absHatX, 0)
	at(m, absX, 0)
	assert.Equal(t, []string{"left"}, at(m, absX, -30000))
}

func TestLostEventsStartOver(t *testing.T) {
	m := stickMapper(0)
	at(m, absHatX, 1)
	m.feed(evSyn, synDropped, 0)
	m.feed(evKey, btnSouth, 1)
	assert.Empty(t, m.feed(evSyn, synReport, 0))
	assert.Empty(t, m.held)
	m.feed(evKey, btnSouth, 1)
	assert.Equal(t, []string{"accept"}, m.feed(evSyn, synReport, 0))
}

func TestButtonsFollowTheirPlaceOnThePad(t *testing.T) {
	xbox := actionsOf(LayoutXbox, vendorMicrosoft, "xpad")
	assert.Equal(t, "play", xbox[btnNorth])
	assert.Equal(t, "menu", xbox[btnWest])
	assert.Equal(t, "accept", xbox[btnSouth])
	assert.Equal(t, "search", xbox[btnThumbR])
	sony := actionsOf(LayoutPlayStation, vendorSony, "playstation")
	assert.Equal(t, "menu", sony[btnNorth])
	nintendo := actionsOf(LayoutNintendo, vendorNintendo, "nintendo")
	assert.Equal(t, "accept", nintendo[btnEast])
	assert.Equal(t, "back", nintendo[btnSouth])
}

func TestTheDeletingButtonRepeats(t *testing.T) {
	m := stickMapper(0)
	m.feed(evKey, btnNorth, 1)
	assert.Equal(t, []string{"play"}, m.feed(evSyn, synReport, 0), "pressed once")
	assert.Equal(t, "play", m.held)
	assert.False(t, m.dropStick(), "holding it has no limit")
	assert.Equal(t, []string{"left"}, at(m, absX, -30000))
	assert.Empty(t, at(m, absX, 0))
	m.feed(evKey, btnNorth, 0)
	assert.Empty(t, m.feed(evSyn, synReport, 0))
	assert.Empty(t, m.held)
}

func TestTriggers(t *testing.T) {
	stick, pull := axis{-32768, 32767, 0}, axis{0, 255, 0}
	press := func(m *mapper, code uint16, value int32) []string {
		m.feed(evKey, code, value)
		return m.feed(evSyn, synReport, 0)
	}

	xbox := newMapper(nil, map[uint16]axis{absRX: stick, absZ: pull, absRZ: pull})
	assert.Empty(t, at(xbox, absRZ, 60), "resting a finger on it")
	assert.Equal(t, []string{"nextGroup"}, at(xbox, absRZ, 200))
	assert.Empty(t, at(xbox, absRZ, 110), "still held")
	assert.Empty(t, at(xbox, absRZ, 0))
	assert.Equal(t, []string{"previousGroup"}, at(xbox, absZ, 255))

	sony := newMapper(nil, map[uint16]axis{absRX: stick, absZ: pull, absRZ: pull})
	assert.Equal(t, []string{"previousGroup"}, press(sony, btnTL2, 1))
	assert.Empty(t, at(sony, absZ, 255), "button and axis are one press")
	assert.Empty(t, press(sony, btnTL2, 0))
	at(sony, absZ, 0)
	assert.Equal(t, []string{"previousGroup"}, press(sony, btnTL2, 1))

	rightStick := axis{0, 65535, 32768}
	generic := newMapper(nil, map[uint16]axis{absZ: rightStick, absRZ: rightStick, absGas: pull, absBrake: pull})
	assert.Empty(t, at(generic, absZ, 65535), "the right stick")
	assert.Equal(t, []string{"nextGroup"}, at(generic, absGas, 255))

	nintendo := newMapper(nil, map[uint16]axis{absRX: stick})
	assert.Equal(t, []string{"nextGroup"}, press(nintendo, btnTR2, 1))

	held := newMapper(nil, map[uint16]axis{absRX: stick, absZ: {0, 255, 255}, absRZ: pull})
	assert.Empty(t, at(held, absZ, 250), "pulled since before")
}

type fakeInput struct{ dev, sys, raw string }

func newFakeInput(t *testing.T) fakeInput {
	t.Helper()
	oldDev, oldSys, oldRaw := devDir, sysDir, rawDir
	f := fakeInput{dev: t.TempDir(), sys: t.TempDir(), raw: t.TempDir()}
	devDir, sysDir, rawDir = f.dev, f.sys, f.raw
	t.Cleanup(func() { devDir, sysDir, rawDir = oldDev, oldSys, oldRaw })
	return f
}

// add puts a device in place that is already open for writing: a pipe without a writer reads as a pad that is gone.
func (f fakeInput) add(t *testing.T, event, name, keys string) *os.File {
	t.Helper()
	return f.addMade(t, event, name, keys, vendorMicrosoft, "028e")
}

func (f fakeInput) addMade(t *testing.T, event, name, keys, vendor, product string) *os.File {
	t.Helper()
	dir := filepath.Join(f.sys, event, "device")
	require.NoError(t, os.MkdirAll(filepath.Join(dir, "capabilities"), 0o755))
	require.NoError(t, os.MkdirAll(filepath.Join(dir, "id"), 0o755))
	for file, text := range map[string]string{"name": name, "capabilities/key": keys, "id/vendor": vendor, "id/product": product} {
		require.NoError(t, os.WriteFile(filepath.Join(dir, file), []byte(text+"\n"), 0o600))
	}
	path := filepath.Join(dir, "pipe")
	require.NoError(t, syscall.Mkfifo(path, 0o600))
	pipe, err := os.OpenFile(path, os.O_RDWR, 0)
	require.NoError(t, err)
	t.Cleanup(func() { _ = pipe.Close() })
	require.NoError(t, os.Link(path, filepath.Join(f.dev, event)))
	return pipe
}

func send(t *testing.T, pipe *os.File, kind, code uint16, value int32) {
	t.Helper()
	buf := make([]byte, eventSize*2)
	binary.NativeEndian.PutUint16(buf[eventStart:], kind)
	binary.NativeEndian.PutUint16(buf[eventStart+2:], code)
	binary.NativeEndian.PutUint32(buf[eventStart+4:], uint32(value))
	_, err := pipe.Write(buf)
	require.NoError(t, err)
}

func next(t *testing.T, presses chan Press) Press {
	t.Helper()
	select {
	case p := <-presses:
		return p
	case <-time.After(5 * time.Second):
		t.Fatal("no press arrived")
		return Press{}
	}
}

func TestWatcherFollowsPads(t *testing.T) {
	const padKeys, keyboardKeys = "7cdb000000000000 0 0 0 0", "e420 70000 0 0 0 0"
	input := newFakeInput(t)
	input.add(t, "event0", "Keyboard", keyboardKeys)

	presses, changes := make(chan Press, 64), make(chan struct{}, 64)
	w, err := New(func(p Press) { presses <- p }, func() { changes <- struct{}{} })
	require.NoError(t, err)
	t.Cleanup(w.Close)
	assert.Empty(t, w.Pads())
	w.Listen(true)

	pipe := input.add(t, "event1", "Pad", padKeys)
	<-changes
	assert.Equal(t, []Pad{{Name: "Pad", Layout: LayoutXbox}}, w.Pads())

	send(t, pipe, evKey, btnSouth, 1)
	assert.Equal(t, Press{Action: "accept", Layout: LayoutXbox}, next(t, presses))

	send(t, pipe, evAbs, absHatX, 1)
	assert.Equal(t, Press{Action: "right", Layout: LayoutXbox}, next(t, presses))
	assert.Equal(t, Press{Action: "right", Repeat: true, Layout: LayoutXbox}, next(t, presses))
	send(t, pipe, evAbs, absHatX, 0)
	time.Sleep(repeatInterval * 2)
	for len(presses) > 0 {
		<-presses
	}
	time.Sleep(repeatInterval * 3)
	assert.Empty(t, presses, "a released direction stops repeating")

	w.Listen(false)
	send(t, pipe, evKey, btnSouth, 1)
	time.Sleep(50 * time.Millisecond)
	assert.Empty(t, presses, "a game has the pad to itself")

	require.NoError(t, os.Remove(filepath.Join(input.dev, "event1")))
	<-changes
	assert.Empty(t, w.Pads())
}

func TestStuckStickStopsRepeating(t *testing.T) {
	old := stickLimit
	stickLimit = 700 * time.Millisecond
	input := newFakeInput(t)
	pipe := input.add(t, "event1", "Pad", "7cdb000000000000 0 0 0 0")
	presses := make(chan Press, 64)
	w, err := New(func(p Press) { presses <- p }, func() {})
	require.NoError(t, err)
	t.Cleanup(func() {
		w.Close()
		time.Sleep(50 * time.Millisecond)
		stickLimit = old
	})
	w.Listen(true)

	send(t, pipe, evAbs, absX, -30000)
	assert.Equal(t, "left", next(t, presses).Action)
	assert.True(t, next(t, presses).Repeat)
	time.Sleep(stickLimit + repeatInterval)
	for len(presses) > 0 {
		<-presses
	}
	send(t, pipe, evAbs, absX, -29000)
	time.Sleep(repeatDelay + repeatInterval)
	assert.Empty(t, presses)

	send(t, pipe, evAbs, absX, 0)
	send(t, pipe, evAbs, absX, 30000)
	assert.Equal(t, Press{Action: "right", Layout: LayoutXbox}, next(t, presses))
}

func TestPadsGamesCannotOpen(t *testing.T) {
	input := newFakeInput(t)
	input.add(t, "event1", "Pad", "7cdb000000000000 0 0 0 0")
	input.add(t, "event2", "Other pad", "7cdb000000000000 0 0 0 0")
	for event, raw := range map[string]string{"event1": "hidraw3", "event2": "hidraw4"} {
		require.NoError(t, os.MkdirAll(filepath.Join(input.sys, event, "device", "device", "hidraw", raw), 0o755))
	}
	require.NoError(t, os.WriteFile(filepath.Join(input.raw, "hidraw3"), nil, 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(input.raw, "hidraw4"), nil, 0o000))

	w, err := New(func(Press) {}, func() {})
	require.NoError(t, err)
	t.Cleanup(w.Close)
	assert.Equal(t, []Pad{{Name: "Pad", Layout: LayoutXbox}, {Name: "Other pad", Layout: LayoutXbox, Closed: true}}, w.Pads())

	require.NoError(t, os.Chmod(filepath.Join(input.raw, "hidraw4"), 0o600))
	assert.False(t, w.Pads()[1].Closed, "udev rules arrived")
}

func TestRulesPackage(t *testing.T) {
	path := filepath.Join(t.TempDir(), "os-release")
	require.NoError(t, os.WriteFile(path, []byte("ID=cachyos\nID_LIKE=arch\n"), 0o644))
	assert.Equal(t, "steam-devices", RulesPackage(path))
	assert.Empty(t, RulesPackage(filepath.Join(t.TempDir(), "missing")))
}

func TestSteamCopyOfAPadIsIgnored(t *testing.T) {
	const padKeys = "7cdb000000000000 0 0 0 0"
	input := newFakeInput(t)
	presses, changes := make(chan Press, 64), make(chan struct{}, 64)
	w, err := New(func(p Press) { presses <- p }, func() { changes <- struct{}{} })
	require.NoError(t, err)
	t.Cleanup(w.Close)
	w.Listen(true)

	pad := input.add(t, "event1", "Pad", padKeys)
	<-changes
	copied := input.addMade(t, "event2", "Steam Virtual Gamepad", padKeys, vendorValve, productSteamVirtual)
	<-changes
	assert.Equal(t, []Pad{{Name: "Pad", Layout: LayoutXbox}}, w.Pads())

	send(t, copied, evKey, btnSouth, 1)
	send(t, pad, evKey, btnEast, 1)
	assert.Equal(t, "back", next(t, presses).Action)
	time.Sleep(50 * time.Millisecond)
	assert.Empty(t, presses, "the copy's press is not counted again")

	require.NoError(t, os.Remove(filepath.Join(input.dev, "event1")))
	<-changes
	assert.Equal(t, []Pad{{Name: "Steam Virtual Gamepad", Layout: LayoutXbox}}, w.Pads())
	send(t, copied, evKey, btnSouth, 1)
	assert.Equal(t, "accept", next(t, presses).Action, "alone, Steam's pad is used")
}
