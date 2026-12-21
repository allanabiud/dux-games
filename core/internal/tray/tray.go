// Package tray shows a StatusNotifierItem with a menu. It lives in the backend because the UI ends with the window.
// The D-Bus side follows Dux Music by Marlon Kranz (MIT).
package tray

import (
	"context"
	"fmt"
	"os"
	"slices"
	"sync"
	"time"

	"github.com/duxlabs-dev/dux-go/log"
	"github.com/godbus/dbus/v5"
	"github.com/godbus/dbus/v5/introspect"
	"github.com/godbus/dbus/v5/prop"
)

const (
	watcherName = "org.kde.StatusNotifierWatcher"
	itemPath    = dbus.ObjectPath("/StatusNotifierItem")
	itemIface   = "org.kde.StatusNotifierItem"
	callTimeout = 5 * time.Second
)

type Config struct {
	ID       string
	Title    string
	IconName string
	Activate func()
}

type State struct {
	Shown bool
	Tip   string
	Menu  []Entry
}

// Entry without a label is a separator.
type Entry struct {
	Label string
	Run   func()
}

type Tray struct {
	conn  *dbus.Conn
	props *prop.Properties
	cfg   Config
	name  string

	// updating keeps whole updates in order, mu guards what D-Bus calls read meanwhile.
	updating   sync.Mutex
	mu         sync.Mutex
	state      State
	registered bool
	revision   uint32
}

type pixmap struct {
	Width, Height int32
	Data          []byte
}

type toolTip struct {
	Icon    string
	Pixmaps []pixmap
	Title   string
	Text    string
}

// Start shows nothing until the first Update that asks for it.
func Start(cfg Config) (*Tray, error) {
	conn, err := dbus.ConnectSessionBus()
	if err != nil {
		return nil, err
	}
	t := &Tray{conn: conn, cfg: cfg, name: fmt.Sprintf("%s-%d-1", itemIface, os.Getpid())}
	if err := t.export(); err != nil {
		_ = conn.Close()
		return nil, err
	}
	return t, nil
}

func (t *Tray) Close() { _ = t.conn.Close() }

func (t *Tray) export() error {
	fixed := func(value any) *prop.Prop { return &prop.Prop{Value: value, Emit: prop.EmitFalse} }
	props, err := prop.Export(t.conn, itemPath, prop.Map{itemIface: {
		"Category":   fixed("ApplicationStatus"),
		"Id":         fixed(t.cfg.ID),
		"Title":      fixed(t.cfg.Title),
		"Status":     fixed("Active"),
		"WindowId":   fixed(int32(0)),
		"IconName":   fixed(t.cfg.IconName),
		"IconPixmap": fixed([]pixmap{}),
		"ToolTip":    fixed(toolTip{Title: t.cfg.Title, Pixmaps: []pixmap{}}),
		"ItemIsMenu": fixed(false),
		"Menu":       fixed(menuPath),
	}})
	if err != nil {
		return err
	}
	t.props = props
	if err := t.conn.Export(itemMethods{t}, itemPath, itemIface); err != nil {
		return err
	}
	node := &introspect.Node{Name: string(itemPath), Interfaces: []introspect.Interface{
		introspect.IntrospectData, prop.IntrospectData,
		{Name: itemIface, Methods: introspect.Methods(itemMethods{}), Properties: props.Introspection(itemIface),
			Signals: []introspect.Signal{{Name: "NewToolTip"}}},
	}}
	if err := t.conn.Export(introspect.NewIntrospectable(node), itemPath, "org.freedesktop.DBus.Introspectable"); err != nil {
		return err
	}
	if err := t.exportMenu(); err != nil {
		return err
	}
	if err := t.conn.AddMatchSignal(dbus.WithMatchSender("org.freedesktop.DBus"),
		dbus.WithMatchMember("NameOwnerChanged"), dbus.WithMatchArg(0, watcherName)); err != nil {
		return err
	}
	signals := make(chan *dbus.Signal, 4)
	t.conn.Signal(signals)
	go t.watch(signals)
	return nil
}

// watch registers again when the panel with the tray restarts.
func (t *Tray) watch(signals <-chan *dbus.Signal) {
	for s := range signals {
		if s.Name != "org.freedesktop.DBus.NameOwnerChanged" || len(s.Body) != 3 {
			continue
		}
		owner, _ := s.Body[2].(string)
		t.updating.Lock()
		if owner == "" {
			t.setRegistered(false)
		} else if t.current().Shown {
			t.register()
		}
		t.updating.Unlock()
	}
}

// Visible is false without a tray to show the icon.
func (t *Tray) Visible() bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.state.Shown && t.registered
}

func (t *Tray) Update(next State) {
	t.updating.Lock()
	defer t.updating.Unlock()

	t.mu.Lock()
	previous := t.state
	t.state = next
	menuChanged := !slices.EqualFunc(previous.Menu, next.Menu, func(a, b Entry) bool { return a.Label == b.Label })
	if menuChanged {
		t.revision++
	}
	revision := t.revision
	t.mu.Unlock()

	if previous.Tip != next.Tip {
		t.props.SetMust(itemIface, "ToolTip", toolTip{Title: t.cfg.Title, Pixmaps: []pixmap{}, Text: next.Tip})
		t.emit(itemPath, itemIface+".NewToolTip")
	}
	if menuChanged {
		t.emit(menuPath, menuIface+".LayoutUpdated", revision, rootID)
	}
	switch {
	case next.Shown && !previous.Shown:
		t.show()
	case !next.Shown && previous.Shown:
		t.setRegistered(false)
		// The tray drops the icon together with the name.
		_, _ = t.conn.ReleaseName(t.name)
	}
}

func (t *Tray) show() {
	reply, err := t.conn.RequestName(t.name, dbus.NameFlagDoNotQueue)
	if err != nil || reply != dbus.RequestNameReplyPrimaryOwner && reply != dbus.RequestNameReplyAlreadyOwner {
		log.Warnf("no tray icon, cannot own %s: %v", t.name, err)
		return
	}
	t.register()
}

func (t *Tray) register() {
	ctx, cancel := context.WithTimeout(context.Background(), callTimeout)
	defer cancel()
	err := t.conn.Object(watcherName, "/StatusNotifierWatcher").
		CallWithContext(ctx, watcherName+".RegisterStatusNotifierItem", 0, t.name).Err
	if err != nil {
		log.Debugf("no tray: %v", err)
	}
	t.setRegistered(err == nil)
}

func (t *Tray) setRegistered(value bool) {
	t.mu.Lock()
	t.registered = value
	t.mu.Unlock()
}

func (t *Tray) current() State {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.state
}

func (t *Tray) emit(path dbus.ObjectPath, name string, args ...any) {
	if err := t.conn.Emit(path, name, args...); err != nil {
		log.Debugf("tray: %v", err)
	}
}

type itemMethods struct{ t *Tray }

func (m itemMethods) Activate(_, _ int32) *dbus.Error {
	go m.t.cfg.Activate()
	return nil
}

func (m itemMethods) SecondaryActivate(_, _ int32) *dbus.Error { return nil }

func (m itemMethods) Scroll(_ int32, _ string) *dbus.Error { return nil }
