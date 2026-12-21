// Package awake keeps the screen from dimming or locking while a game runs.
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
)

type Keeper struct {
	hold func() (release func(), err error)

	mu      sync.Mutex
	release func()
}

func New(appName string) *Keeper {
	return &Keeper{hold: func() (func(), error) { return inhibit(appName) }}
}

// Update asks whether to stay awake under the lock, so that calls arriving out of order still end up right.
func (k *Keeper) Update(wanted func() bool) {
	k.mu.Lock()
	defer k.mu.Unlock()
	want := wanted()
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

func inhibit(appName string) (func(), error) {
	if release, err := screenSaver(appName); err == nil {
		return release, nil
	}
	return logind(appName)
}

// screenSaver lasts as long as the connection, so it gets one of its own.
func screenSaver(appName string) (func(), error) {
	conn, err := dbus.ConnectSessionBus()
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), callTimeout)
	defer cancel()
	const iface = "org.freedesktop.ScreenSaver"
	saver := conn.Object(iface, "/org/freedesktop/ScreenSaver")
	var cookie uint32
	if err := saver.CallWithContext(ctx, iface+".Inhibit", 0, appName, reason).Store(&cookie); err != nil {
		_ = conn.Close()
		return nil, err
	}
	return func() {
		ctx, cancel := context.WithTimeout(context.Background(), callTimeout)
		defer cancel()
		_ = saver.CallWithContext(ctx, iface+".UnInhibit", 0, cookie).Err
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
