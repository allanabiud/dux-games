package backend

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/allanabiud/dux-games/core/internal/compat"
	"github.com/allanabiud/dux-games/core/internal/library"
	"github.com/duxlabs-dev/dux-go/atomicfile"
	"github.com/duxlabs-dev/dux-go/ipc"
	"github.com/duxlabs-dev/dux-go/ipc/params"
	"github.com/duxlabs-dev/dux-go/log"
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
	b.mu.Lock()
	old := b.retiring[finished]
	delete(b.retiring, finished)
	b.mu.Unlock()
	if old != "" {
		b.retire(old)
	}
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

// runnerChecks is how often the latest runners in use are checked for a newer build.
const runnerChecks = 7 * 24 * time.Hour

func (b *Backend) handleRunnerUpdateLatest(_ context.Context, w *ipc.ConnWriter, req ipc.Request, _ *ipc.Subscriber) {
	respond(w, req, nil, b.updateLatest(params.StringOpt(req.Params, "project", "")))
}

// updateLatest downloads the newest build of a project. Once it is ready, the build the latest runner used until then
// is removed, unless something still needs it.
func (b *Backend) updateLatest(project string) error {
	name, previous, err := b.compat.UpdateLatest(b.ctx, project)
	if err != nil || name == "" || previous == "" {
		return err
	}
	b.mu.Lock()
	b.retiring[name] = previous
	b.mu.Unlock()
	return nil
}

// retire removes a build the latest runner no longer uses, unless a game was set to it, it is the default or a game
// is running with it.
func (b *Backend) retire(id string) {
	pinned := slices.ContainsFunc(b.library.List(), func(g library.Game) bool { return g.Runner == id })
	if pinned || b.compat.Chosen() == id || b.runnerInUse(id) {
		return
	}
	if err := b.compat.Remove(id); err != nil {
		log.Warnf("cannot remove %s: %v", id, err)
	}
}

// autoUpdateRunners looks for newer builds of the latest runners in use at most once a week, when the app starts or a
// game ends. A look that failed is tried again the next time.
func (b *Backend) autoUpdateRunners() {
	projects := b.latestInUse()
	if !readSettings(b.settingsPath).RunnerUpdates || len(projects) == 0 || b.ctx.Err() != nil {
		return
	}
	checked := filepath.Join(b.stateDir, "runner-check")
	if info, err := os.Stat(checked); err == nil && time.Since(info.ModTime()) < runnerChecks {
		return
	}
	for _, project := range projects {
		if err := b.updateLatest(project); err != nil {
			log.Warnf("cannot update the latest %s: %v", project, err)
			return
		}
	}
	if err := atomicfile.WriteFileMkdir(checked, []byte(time.Now().Format(time.RFC3339)+"\n"), 0o600, 0o700); err != nil {
		log.Warnf("cannot note the runner check: %v", err)
	}
}

// latestInUse has the projects whose latest build the default or a game runs with.
func (b *Backend) latestInUse() []string {
	projects := []string{}
	add := func(id string) {
		if project := compat.LatestProject(id); project != "" && !slices.Contains(projects, project) {
			projects = append(projects, project)
		}
	}
	add(b.compat.Chosen())
	for _, game := range b.library.List() {
		if game.Platform == library.Windows && game.Launcher == "" {
			add(game.Runner)
		}
	}
	return projects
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
