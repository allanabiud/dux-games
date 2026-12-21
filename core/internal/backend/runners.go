package backend

import (
	"context"
	"errors"
	"strings"

	"github.com/allanabiud/dux-games/core/internal/library"
	"github.com/duxlabs-dev/dux-go/ipc"
	"github.com/duxlabs-dev/dux-go/ipc/params"
)

func (b *Backend) publishRunners() {
	b.publishing.Lock()
	defer b.publishing.Unlock()
	b.bus.Publish(topicRunners, b.compat.State())
}

func (b *Backend) publishDownloads(finished string) {
	b.publishing.Lock()
	defer b.publishing.Unlock()
	b.bus.Publish(topicDownloads, map[string]any{"downloads": b.compat.Downloads(), "finished": finished})
}

// downloadsChanged runs for every step of a download, of which the tray only shows the start and the end.
func (b *Backend) downloadsChanged(finished string) {
	b.publishDownloads(finished)
	installing := b.compat.Installing()
	b.mu.Lock()
	changed := installing != b.installing
	b.installing = installing
	b.mu.Unlock()
	if !changed {
		return
	}
	go b.updateTray()
	if installing == "" {
		b.idle("")
	}
}

func (b *Backend) handleRunners(_ context.Context, w *ipc.ConnWriter, req ipc.Request, _ *ipc.Subscriber) {
	w.Respond(req.ID, b.compat.State())
}

func (b *Backend) handleRunnersAvailable(ctx context.Context, w *ipc.ConnWriter, req ipc.Request, _ *ipc.Subscriber) {
	builds, err := b.compat.Available(ctx)
	respond(w, req, map[string]any{"builds": builds}, err)
}

// handleRunnerInstall also goes on with a paused download. It uses the context of the app: the download goes on when the window closes.
func (b *Backend) handleRunnerInstall(_ context.Context, w *ipc.ConnWriter, req ipc.Request, _ *ipc.Subscriber) {
	respond(w, req, nil, b.compat.Install(b.ctx, params.StringOpt(req.Params, "name", "")))
}

func (b *Backend) handleRunnerCancel(_ context.Context, w *ipc.ConnWriter, req ipc.Request, _ *ipc.Subscriber) {
	b.compat.Cancel(params.StringOpt(req.Params, "name", ""))
	respond(w, req, nil, nil)
}

func (b *Backend) handleRunnerPause(_ context.Context, w *ipc.ConnWriter, req ipc.Request, _ *ipc.Subscriber) {
	respond(w, req, nil, b.compat.Pause(params.StringOpt(req.Params, "name", "")))
}

func (b *Backend) handleRunnerDefault(_ context.Context, w *ipc.ConnWriter, req ipc.Request, _ *ipc.Subscriber) {
	respond(w, req, nil, b.compat.SetDefault(params.StringOpt(req.Params, "id", "")))
}

// handleRunnerRemove gives the games that were set to the build the default runner instead.
func (b *Backend) handleRunnerRemove(_ context.Context, w *ipc.ConnWriter, req ipc.Request, _ *ipc.Subscriber) {
	id := params.StringOpt(req.Params, "id", "")
	if b.runnerInUse(id) {
		respond(w, req, nil, errors.New("a game is running with it"))
		return
	}
	if err := b.compat.Remove(id); err != nil {
		respond(w, req, nil, err)
		return
	}
	for _, game := range b.library.List() {
		if game.Runner == id {
			_ = b.library.Update(game.ID, func(g *library.Game) { g.Runner = "" })
		}
	}
	b.publishGames()
	respond(w, req, nil, nil)
}

func (b *Backend) runnerInUse(id string) bool {
	standard := b.compat.Default(b.compat.List())
	if b.setup.uses(id, standard) {
		return true
	}
	for running := range b.runner.Running() {
		game, err := b.library.Get(strings.TrimPrefix(running, toolKey("")))
		if err != nil || game.Platform != library.Windows || game.Launcher != "" {
			continue
		}
		if game.Runner == id || game.Runner == "" && standard == id {
			return true
		}
	}
	return false
}

func (b *Backend) handleGetDXVK(_ context.Context, w *ipc.ConnWriter, req ipc.Request, _ *ipc.Subscriber) {
	respond(w, req, nil, b.compat.GetDXVK(b.ctx))
}

func (b *Backend) handleRemoveDXVK(_ context.Context, w *ipc.ConnWriter, req ipc.Request, _ *ipc.Subscriber) {
	respond(w, req, nil, b.compat.RemoveDXVK())
}
