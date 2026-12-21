package backend

import (
	"cmp"
	"context"
	"encoding/json"
	"os"
	"slices"

	"github.com/allanabiud/dux-games/core/internal/library"
	"github.com/allanabiud/dux-games/core/internal/tray"
	"github.com/duxlabs-dev/dux-go/ipc"
	"github.com/duxlabs-dev/dux-go/ipc/params"
	"github.com/duxlabs-dev/dux-go/log"
)

const (
	trayAlways  = "always"
	trayPlaying = "playing"

	recentGames = 5
)

// window is the state of the UI process, guarded by Backend.mu.
type window struct {
	hidden bool
	// reopen brings the window back once the last game is over.
	reopen   bool
	open     chan string
	trayMode string
}

// readTrayMode is for the time before the UI reports its settings.
func readTrayMode(settings string) string {
	stored := struct {
		TrayIcon string `json:"trayIcon"`
	}{TrayIcon: trayPlaying}
	if data, err := os.ReadFile(settings); err == nil {
		_ = json.Unmarshal(data, &stored)
	}
	return stored.TrayIcon
}

func (b *Backend) startTray(appName string) {
	t, err := tray.Start(tray.Config{
		ID:       "io.github.allanabiud.DuxGames",
		Title:    appName,
		IconName: "dev.duxlabs.games",
		Activate: func() { b.showWindow("") },
	})
	if err != nil {
		log.Debugf("no tray: %v", err)
		return
	}
	b.mu.Lock()
	b.tray = t
	b.mu.Unlock()
	b.updateTray()
}

func (b *Backend) updateTray() {
	b.trayOrder.Lock()
	defer b.trayOrder.Unlock()
	b.mu.Lock()
	t, mode := b.tray, b.window.trayMode
	b.mu.Unlock()
	if t == nil {
		return
	}
	running := b.runner.Running()
	state := tray.State{Shown: mode == trayAlways || mode == trayPlaying && len(running) > 0}
	if state.Shown {
		state.Tip, state.Menu = b.trayMenu(running)
	}
	t.Update(state)
}

func (b *Backend) trayMenu(running map[string]int64) (string, []tray.Entry) {
	menu := []tray.Entry{{Label: "Open Dux Games", Run: func() { b.showWindow("") }}}
	games := b.library.List()
	playing := slices.DeleteFunc(slices.Clone(games), func(g library.Game) bool {
		_, is := running[g.ID]
		return !is
	})
	var tip string
	switch {
	case len(playing) > 0:
		tip = "Playing " + playing[0].Name
		menu = append(menu, tray.Entry{})
		for _, g := range playing {
			menu = append(menu, tray.Entry{Label: "Stop " + g.Name, Run: func() { _ = b.runner.Stop(g.ID, false) }})
		}
	default:
		recent := recentlyPlayed(games)
		if len(recent) > 0 {
			menu = append(menu, tray.Entry{})
		}
		for _, g := range recent {
			menu = append(menu, tray.Entry{Label: "Play " + g.Name, Run: func() { b.launchFromTray(g.ID) }})
		}
	}
	return tip, append(menu, tray.Entry{}, tray.Entry{Label: "Quit", Run: b.quit})
}

func recentlyPlayed(games []library.Game) []library.Game {
	recent := slices.DeleteFunc(slices.Clone(games), func(g library.Game) bool { return g.Hidden || g.LastPlayed == 0 })
	slices.SortStableFunc(recent, func(a, c library.Game) int { return cmp.Compare(c.LastPlayed, a.LastPlayed) })
	return recent[:min(len(recent), recentGames)]
}

// launchFromTray opens the window for a game that does not start, where it can be put right.
func (b *Backend) launchFromTray(id string) {
	if err := b.launch(id); err != nil {
		log.Warnf("cannot start from the tray: %v", err)
		b.showWindow(id)
	}
}

func (b *Backend) showWindow(selected string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if !b.window.hidden {
		b.bus.Publish(topicUI, map[string]any{"action": "show"})
		return
	}
	b.window.hidden, b.window.reopen = false, false
	select {
	case b.window.open <- selected:
	default:
	}
}

// staysHidden tells whether anything keeps the app going without a window.
func (b *Backend) staysHidden() bool {
	if len(b.runner.Running()) > 0 {
		return true
	}
	b.mu.Lock()
	t, mode := b.tray, b.window.trayMode
	b.mu.Unlock()
	return mode == trayAlways && t != nil && t.Visible()
}

// gamesOver runs whenever a game ended.
func (b *Backend) gamesOver(last string) {
	if len(b.runner.Running()) > 0 {
		return
	}
	b.mu.Lock()
	hidden, reopen := b.window.hidden, b.window.reopen
	b.mu.Unlock()
	switch {
	case !hidden:
	case reopen:
		b.showWindow(last)
	case !b.staysHidden():
		b.quit()
	}
}

func (b *Backend) handleShow(_ context.Context, w *ipc.ConnWriter, req ipc.Request, _ *ipc.Subscriber) {
	b.showWindow("")
	w.Respond(req.ID, map[string]any{"ok": true})
}

// handleClose runs when the window closes. The UI ends itself when the app stays.
func (b *Backend) handleClose(_ context.Context, w *ipc.ConnWriter, req ipc.Request, _ *ipc.Subscriber) {
	if !b.staysHidden() {
		w.Respond(req.ID, map[string]any{"staying": false})
		b.quit()
		return
	}
	b.mu.Lock()
	b.window.hidden, b.window.reopen = true, params.BoolOpt(req.Params, "reopen", false)
	select {
	case <-b.window.open:
	default:
	}
	b.mu.Unlock()
	if b.pads != nil {
		b.pads.Listen(false)
	}
	w.Respond(req.ID, map[string]any{"staying": true})
	// The last game may have ended in between.
	b.gamesOver("")
}

// handleWait answers the UI host once the window should open again.
func (b *Backend) handleWait(ctx context.Context, w *ipc.ConnWriter, req ipc.Request, _ *ipc.Subscriber) {
	b.mu.Lock()
	if len(b.window.open) == 0 {
		b.window.hidden = true
	}
	b.mu.Unlock()
	select {
	case <-ctx.Done():
	case selected := <-b.window.open:
		w.Respond(req.ID, map[string]any{"selected": selected})
	}
}

func (b *Backend) handleTray(_ context.Context, w *ipc.ConnWriter, req ipc.Request, _ *ipc.Subscriber) {
	b.mu.Lock()
	b.window.trayMode = params.StringOpt(req.Params, "icon", trayPlaying)
	b.mu.Unlock()
	b.updateTray()
	w.Respond(req.ID, map[string]any{"ok": true})
}

func (b *Backend) handleQuit(_ context.Context, w *ipc.ConnWriter, req ipc.Request, _ *ipc.Subscriber) {
	w.Respond(req.ID, map[string]any{"ok": true})
	b.quit()
}
