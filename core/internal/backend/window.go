package backend

import (
	"context"

	"github.com/duxlabs-dev/dux-go/ipc"
	"github.com/duxlabs-dev/dux-go/ipc/params"
)

// window is the state of the UI process, guarded by Backend.mu.
type window struct {
	hidden bool
	// reopen brings the window back once the last game is over.
	reopen   bool
	open     chan string
	trayMode string
}

func (b *Backend) showWindow(selected string) {
	go b.updateSteam()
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
	if len(b.runner.Running()) > 0 || b.compat.Installing() != "" || b.setup.busy() {
		return true
	}
	b.mu.Lock()
	t, mode := b.tray, b.window.trayMode
	b.mu.Unlock()
	return mode == trayAlways && t != nil && t.Visible()
}

// idle runs whenever a game or a download ended.
func (b *Backend) idle(last string) {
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
	// The last game or download may have ended in between.
	b.idle("")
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

func (b *Backend) handleQuit(_ context.Context, w *ipc.ConnWriter, req ipc.Request, _ *ipc.Subscriber) {
	w.Respond(req.ID, map[string]any{"ok": true})
	b.quit()
}
