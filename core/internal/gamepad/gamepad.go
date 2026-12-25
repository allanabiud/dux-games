// Package gamepad reads game controllers. Nothing polls: the kernel wakes it when a pad comes, goes, or is used,
// and pads are only open while someone listens, so a running game has them to itself.
package gamepad

import (
	"encoding/binary"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/allanabiud/dux-games/core/internal/osrelease"
	"unsafe"

	"github.com/duxlabs-dev/dux-go/log"
)

const (
	repeatDelay    = 380 * time.Millisecond
	repeatInterval = 100 * time.Millisecond

	eventSize  = int(unsafe.Sizeof(syscall.Timeval{})) + 8
	eventStart = eventSize - 8
)

// Where the kernel lists input devices. Tests point these at a folder of their own.
var (
	devDir = "/dev/input"
	sysDir = "/sys/class/input"
	rawDir = "/dev"
)

// readWrite asks access(2) for reading and writing.
const readWrite = 0x4 | 0x2

// stickLimit is how long a stick may point one way before it counts as stuck there.
var stickLimit = 5 * time.Second

type Pad struct {
	Name   string `json:"name"`
	Layout string `json:"layout"`
	// Closed is true when games cannot open the pad's raw device, which needs udev rules such as steam-devices.
	Closed bool `json:"closed,omitempty"`
}

type Press struct {
	Action string `json:"action"`
	Repeat bool   `json:"repeat"`
	Layout string `json:"layout"`
}

type device struct {
	pad Pad
	// hidraw is the pad's raw device, if it has one.
	hidraw  string
	actions map[uint16]string
	file    *os.File
	// virtual is the copy of a pad that Steam Input makes, which sends each press again.
	virtual bool
}

type Watcher struct {
	onPress  func(Press)
	onChange func()
	notify   *os.File

	mu sync.Mutex
	// By event name. Devices that are no gamepad are kept as nil, so they are looked at once.
	devices   map[string]*device
	listening bool
	closed    bool
}

func New(onPress func(Press), onChange func()) (*Watcher, error) {
	fd, err := syscall.InotifyInit1(syscall.IN_CLOEXEC | syscall.IN_NONBLOCK)
	if err != nil {
		return nil, err
	}
	// Permissions arrive a moment after the device, as a change of attributes.
	if _, err := syscall.InotifyAddWatch(fd, devDir, syscall.IN_CREATE|syscall.IN_DELETE|syscall.IN_ATTRIB); err != nil {
		_ = syscall.Close(fd)
		return nil, err
	}
	w := &Watcher{
		onPress:  onPress,
		onChange: onChange,
		notify:   os.NewFile(uintptr(fd), "inotify"),
		devices:  map[string]*device{},
	}
	w.sync(nil)
	go w.watch()
	return w, nil
}

func (w *Watcher) Pads() []Pad {
	w.mu.Lock()
	defer w.mu.Unlock()
	names := make([]string, 0, len(w.devices))
	real := w.hasReal()
	for name, d := range w.devices {
		if d != nil && (!d.virtual || !real) {
			names = append(names, name)
		}
	}
	slices.Sort(names)
	pads := make([]Pad, 0, len(names))
	for _, name := range names {
		d := w.devices[name]
		pad := d.pad
		// Permissions are looked at now, since udev sets them a moment after the device appears.
		pad.Closed = d.hidraw != "" && syscall.Access(d.hidraw, readWrite) != nil
		pads = append(pads, pad)
	}
	return pads
}

func (w *Watcher) Listen(on bool) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.closed || on == w.listening {
		return
	}
	w.listening = on
	for _, d := range w.devices {
		w.release(d)
		w.open(d)
	}
}

func (w *Watcher) Close() {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.closed, w.listening = true, false
	for _, d := range w.devices {
		w.release(d)
	}
	_ = w.notify.Close()
}

func (w *Watcher) watch() {
	buf := make([]byte, 4096)
	for {
		n, err := w.notify.Read(buf)
		if err != nil {
			return
		}
		if w.sync(removals(buf[:n])) {
			w.onChange()
		}
	}
}

// removals names the devices that went away, whose names the next ones may take over at once.
func removals(buf []byte) []string {
	var gone []string
	for len(buf) >= syscall.SizeofInotifyEvent {
		mask := binary.NativeEndian.Uint32(buf[4:])
		end := syscall.SizeofInotifyEvent + int(binary.NativeEndian.Uint32(buf[12:]))
		if end > len(buf) {
			break
		}
		if mask&syscall.IN_DELETE != 0 {
			gone = append(gone, strings.TrimRight(string(buf[syscall.SizeofInotifyEvent:end]), "\x00"))
		}
		buf = buf[end:]
	}
	return gone
}

// sync compares the known devices with the folder and reports whether a gamepad came or went.
func (w *Watcher) sync(gone []string) bool {
	entries, err := os.ReadDir(devDir)
	if err != nil {
		return false
	}
	present := map[string]bool{}
	for _, entry := range entries {
		if strings.HasPrefix(entry.Name(), "event") {
			present[entry.Name()] = true
		}
	}

	w.mu.Lock()
	defer w.mu.Unlock()
	if w.closed {
		return false
	}
	changed := false
	for name, d := range w.devices {
		if present[name] && !slices.Contains(gone, name) {
			continue
		}
		w.release(d)
		delete(w.devices, name)
		changed = changed || d != nil
	}
	for name := range present {
		if _, known := w.devices[name]; !known {
			d := probe(name)
			w.devices[name] = d
			changed = changed || d != nil
		}
	}
	real := w.hasReal()
	for _, d := range w.devices {
		if d != nil && d.virtual && real {
			w.release(d)
			continue
		}
		w.open(d)
	}
	return changed
}

// hasReal tells whether a pad other than Steam's copies is connected.
func (w *Watcher) hasReal() bool {
	for _, d := range w.devices {
		if d != nil && !d.virtual {
			return true
		}
	}
	return false
}

// probe reads what the kernel publishes about a device, without opening it. Nil when it is no gamepad.
func probe(name string) *device {
	dir := filepath.Join(sysDir, name, "device")
	if !hasBit(readText(filepath.Join(dir, "capabilities", "key")), btnSouth) {
		return nil
	}
	vendor := readText(filepath.Join(dir, "id", "vendor"))
	driver, _ := os.Readlink(filepath.Join(dir, "device", "driver"))
	layout := layoutOf(vendor)
	return &device{
		pad:     Pad{Name: readText(filepath.Join(dir, "name")), Layout: layout},
		hidraw:  hidrawOf(dir),
		actions: actionsOf(layout, vendor, filepath.Base(driver)),
		virtual: vendor == vendorValve && readText(filepath.Join(dir, "id", "product")) == productSteamVirtual,
	}
}

// hidrawOf finds the raw device of the HID device an input device belongs to.
func hidrawOf(dir string) string {
	nodes, _ := filepath.Glob(filepath.Join(dir, "device", "hidraw", "hidraw*"))
	if len(nodes) == 0 {
		return ""
	}
	return filepath.Join(rawDir, filepath.Base(nodes[0]))
}

func readText(path string) string {
	data, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(data))
}

// hasBit looks a bit up in the kernel's notation: words in hexadecimal, the highest first.
func hasBit(words string, bit int) bool {
	fields := strings.Fields(words)
	index := len(fields) - 1 - bit/strconv.IntSize
	if index < 0 {
		return false
	}
	word, err := strconv.ParseUint(fields[index], 16, 64)
	return err == nil && word&(1<<(bit%strconv.IntSize)) != 0
}

func (w *Watcher) open(d *device) {
	if d == nil || d.file != nil || !w.listening {
		return
	}
	name := ""
	for key, known := range w.devices {
		if known == d {
			name = key
		}
	}
	if name == "" {
		return
	}
	file, err := os.OpenFile(filepath.Join(devDir, name), os.O_RDONLY|syscall.O_NONBLOCK, 0)
	if err != nil {
		if !errors.Is(err, os.ErrPermission) {
			log.Warnf("gamepad: %v", err)
		}
		return
	}
	d.file = file
	axes := prepare(file)
	go w.read(file, d.pad.Layout, newMapper(d.actions, axes))
}

func (w *Watcher) release(d *device) {
	if d == nil || d.file == nil {
		return
	}
	_ = d.file.Close()
	d.file = nil
}

func (w *Watcher) current(file *os.File) bool {
	w.mu.Lock()
	defer w.mu.Unlock()
	for _, d := range w.devices {
		if d != nil && d.file == file {
			return true
		}
	}
	return false
}

func (w *Watcher) read(file *os.File, layout string, m *mapper) {
	defer file.Close()
	buf := make([]byte, eventSize*64)
	held := ""
	var since time.Time
	for {
		n, err := file.Read(buf)
		if errors.Is(err, os.ErrDeadlineExceeded) {
			if !w.current(file) {
				return
			}
			if time.Since(since) > stickLimit && m.dropStick() {
				held = ""
				_ = file.SetReadDeadline(time.Time{})
				continue
			}
			w.onPress(Press{Action: held, Repeat: true, Layout: layout})
			_ = file.SetReadDeadline(time.Now().Add(repeatInterval))
			continue
		}
		if err != nil {
			return
		}
		for event := buf[:n]; len(event) >= eventSize; event = event[eventSize:] {
			body := event[eventStart:]
			kind, code := binary.NativeEndian.Uint16(body), binary.NativeEndian.Uint16(body[2:])
			for _, action := range m.feed(kind, code, int32(binary.NativeEndian.Uint32(body[4:]))) {
				if !w.current(file) {
					return
				}
				w.onPress(Press{Action: action, Layout: layout})
			}
		}
		if m.held == held {
			continue
		}
		held, since = m.held, time.Now()
		deadline := time.Time{}
		if held != "" {
			deadline = time.Now().Add(repeatDelay)
		}
		_ = file.SetReadDeadline(deadline)
	}
}

// RulesPackage names the package with udev rules that let games open controllers, where it is known.
func RulesPackage(osRelease string) string {
	switch osrelease.Family(osRelease) {
	case "arch", "fedora", "debian", "ubuntu":
		return "steam-devices"
	}
	return ""
}
