// Package awake keeps the screen from dimming or locking while a game runs, or while the gamepad is used, which the
// desktop does not count as activity.
package awake

import (
	"context"
	"sync"
	"syscall"
	"time"

	"github.com/duxlabs-dev/dux-go/log"
	"github.com/godbus/dbus/v5"
)

const (
	callTimeout = 5 * time.Second
	reason      = "Playing a game"
	// quiet is how long the screen stays awake after the last gamepad press.
	quiet = 5 * time.Minute
)

type Keeper struct {
	hold  func() (release func(), err error)
	quiet time.Duration

	mu      sync.Mutex
	release func()
	playing bool
	until   time.Time
	timer   *time.Timer
}

func New(appName string) *Keeper {
	return &Keeper{hold: func() (func(), error) { return inhibit(appName) }, quiet: quiet}
}

// Update asks whether to stay awake under the lock, so that calls arriving out of order still end up right.
func (k *Keeper) Update(wanted func() bool) {
	k.mu.Lock()
	defer k.mu.Unlock()
	k.playing = wanted()
	k.apply()
}

// Touch keeps the screen awake until a while after the last call. Only the first of a run reaches the bus, and not on
// the caller's goroutine.
func (k *Keeper) Touch() {
	k.mu.Lock()
	defer k.mu.Unlock()
	first := !time.Now().Before(k.until)
	k.until = time.Now().Add(k.quiet)
	if k.timer == nil {
		k.timer = time.AfterFunc(k.quiet, k.refresh)
	} else {
		k.timer.Reset(k.quiet)
	}
	if first {
		go k.refresh()
	}
}

func (k *Keeper) refresh() {
	k.mu.Lock()
	defer k.mu.Unlock()
	k.apply()
}

func (k *Keeper) apply() {
	want := k.playing || time.Now().Before(k.until)
	switch {
	case want && k.release == nil:
		release, err := k.hold()
		if err != nil {
			log.Warnf("cannot keep the screen awake: %v", err)
			return
		}
		k.release = release
	case !want && k.release != nil:
		k.release()
		k.release = nil
	}
}

// GNOME only listens to its session manager, the other desktops to the screen saver, and logind is the last resort.
func inhibit(appName string) (func(), error) {
	if release, err := gnomeSession(appName); err == nil {
		return release, nil
	}
	if release, err := screenSaver(appName); err == nil {
		return release, nil
	}
	return logind(appName)
}

func gnomeSession(appName string) (func(), error) {
	const iface, idle = "org.gnome.SessionManager", uint32(8)
	return sessionInhibit(iface, "/org/gnome/SessionManager", iface+".Inhibit", iface+".Uninhibit", appName, uint32(0), reason, idle)
}

func screenSaver(appName string) (func(), error) {
	const iface = "org.freedesktop.ScreenSaver"
	return sessionInhibit(iface, "/org/freedesktop/ScreenSaver", iface+".Inhibit", iface+".UnInhibit", appName, reason)
}

// sessionInhibit lasts as long as the connection, so it gets one of its own.
func sessionInhibit(dest string, path dbus.ObjectPath, inhibit, uninhibit string, args ...any) (func(), error) {
	conn, err := dbus.ConnectSessionBus()
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), callTimeout)
	defer cancel()
	obj := conn.Object(dest, path)
	var cookie uint32
	if err := obj.CallWithContext(ctx, inhibit, 0, args...).Store(&cookie); err != nil {
		_ = conn.Close()
		return nil, err
	}
	return func() {
		ctx, cancel := context.WithTimeout(context.Background(), callTimeout)
		defer cancel()
		_ = obj.CallWithContext(ctx, uninhibit, 0, cookie).Err
		_ = conn.Close()
	}, nil
}

func logind(appName string) (func(), error) {
	conn, err := dbus.ConnectSystemBus()
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	ctx, cancel := context.WithTimeout(context.Background(), callTimeout)
	defer cancel()
	var fd dbus.UnixFD
	err = conn.Object("org.freedesktop.login1", "/org/freedesktop/login1").
		CallWithContext(ctx, "org.freedesktop.login1.Manager.Inhibit", 0, "idle", appName, reason, "block").Store(&fd)
	if err != nil {
		return nil, err
	}
	syscall.CloseOnExec(int(fd))
	return func() { _ = syscall.Close(int(fd)) }, nil
}
