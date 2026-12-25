package backend

import (
	"context"
	"errors"
	"github.com/duxlabs-dev/dux-go/log"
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
	respond(w, req, nil, b.compat.Install(b.ctx, params.StringOpt(req.Params, "name", ""), ""))
}

// handleRunnerUpdate downloads the newest build of the same project, which then takes the place of the old one.
func (b *Backend) handleRunnerUpdate(ctx context.Context, w *ipc.ConnWriter, req ipc.Request, _ *ipc.Subscriber) {
	id := params.StringOpt(req.Params, "id", "")
	newest, err := b.compat.Newest(ctx, id)
	if err != nil {
		respond(w, req, nil, err)
		return
	}
	for _, r := range b.compat.List() {
		if r.Name == newest.Name {
			b.replaceRunner(id, r.ID)
			respond(w, req, nil, nil)
			return
		}
	}
	respond(w, req, nil, b.compat.Install(b.ctx, newest.Name, id))
}

// replaceRunner moves the games and the default from an old build to its update, and removes the old one unless a game
// is running with it.
func (b *Backend) replaceRunner(old, updated string) {
	busy := b.runnerInUse(old)
	for _, game := range b.library.List() {
		if game.Runner == old {
			_ = b.library.Update(game.ID, func(g *library.Game) { g.Runner = updated })
		}
	}
	if err := b.compat.TakeOver(old, updated); err != nil {
		log.Warnf("cannot make %s the default runner: %v", updated, err)
	}
	if !busy {
		if err := b.compat.Remove(old); err != nil {
			log.Warnf("cannot remove %s: %v", old, err)
		}
	}
	b.publishGames()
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
	runners := b.compat.List()
	runnerOf := func(g library.Game) string { return b.compat.RunnerOf(g, runners) }
	if b.setup.uses(id, runnerOf) {
		return true
	}
	for running := range b.runner.Running() {
		game, err := b.library.Get(strings.TrimPrefix(running, toolKey("")))
		if err != nil || game.Platform != library.Windows || game.Launcher != "" {
			continue
		}
		if runnerOf(game) == id {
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
