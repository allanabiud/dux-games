package backend

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"syscall"
	"time"

	"github.com/allanabiud/dux-games/core/internal/awake"
	"github.com/allanabiud/dux-games/core/internal/gamepad"
	"github.com/allanabiud/dux-games/core/internal/library"
	"github.com/allanabiud/dux-games/core/internal/runner"
	"github.com/duxlabs-dev/dux-go/colorscheme"
	"github.com/duxlabs-dev/dux-go/ipc"
	"github.com/duxlabs-dev/dux-go/log"
	"github.com/duxlabs-dev/dux-go/paths"
)

const (
	APIVersion = 1

	topicUI    = "ui"
	topicGames = "games"
	topicArt   = "art"
	topicPads  = "gamepads"
	topicPress = "gamepad"

	playtimeInterval = time.Minute
)

type Backend struct {
	version string
	bus     *ipc.EventBus
	server  *ipc.Server
	done    chan error
	ctx     context.Context

	library *library.Library
	runner  *runner.Runner
	art     *artwork
	scheme  *colorscheme.Watcher
	pads    *gamepad.Watcher
	awake   *awake.Keeper

	// publishing keeps snapshots in order when several goroutines report a change.
	publishing sync.Mutex

	mu           sync.Mutex
	quitWhenIdle bool
	quit         func()
}

func Start(ctx context.Context, appID, version string) (*Backend, error) {
	app := paths.New(appID)
	dataDir, err := app.DataDir()
	if err != nil {
		return nil, err
	}
	stateDir, err := app.StateDir()
	if err != nil {
		return nil, err
	}
	configDir, err := app.ConfigDir()
	if err != nil {
		return nil, err
	}
	lib, err := library.Open(dataDir)
	if err != nil {
		return nil, err
	}

	b := &Backend{
		version: version,
		bus:     ipc.NewEventBus(),
		done:    make(chan error, 1),
		ctx:     ctx,
		library: lib,
		awake:   awake.New("Dux Games"),
		quit:    func() { _ = syscall.Kill(os.Getpid(), syscall.SIGTERM) },
	}
	b.runner = runner.New(stateDir, b.played)
	b.art = newArtwork(filepath.Join(configDir, "steamgriddb-key"), lib, b.publishGames, b.publishArt)
	b.server = ipc.NewServer(ipc.Config{
		AppName:                appID,
		APIVersion:             APIVersion,
		Capabilities:           []string{"subscribe", topicUI, topicGames, topicArt, topicPads, topicPress, colorscheme.Topic},
		DefaultSubscribeTopics: []string{topicUI},
		Bus:                    b.bus,
		OnSubscribe:            b.replayState,
	}, b.routes().ServeIPC)

	if err := b.server.Listen(); err != nil {
		return nil, err
	}
	b.scheme = colorscheme.New(func(s colorscheme.State) { b.bus.Publish(colorscheme.Topic, s) })
	b.pads, err = gamepad.New(func(p gamepad.Press) { b.bus.Publish(topicPress, p) }, b.publishPads)
	if err != nil {
		log.Warnf("gamepads are not available: %v", err)
	}
	b.runner.Resume()
	go b.keepAwake()
	go func() { b.done <- b.server.Serve(ctx) }()
	go b.recordPlaytime(ctx)
	if cacheDir, err := app.CacheDir(); err == nil {
		go pruneCache(filepath.Join(cacheDir, "imagecache"), time.Now())
	}
	return b, nil
}

func (b *Backend) SocketPath() string { return b.server.SocketPath() }

func (b *Backend) Done() <-chan error { return b.done }

func (b *Backend) Close() {
	b.runner.Flush()
	b.scheme.Close()
	if b.pads != nil {
		b.pads.Close()
	}
	_ = b.server.Close()
}

func (b *Backend) replayState(topics []string, _ *ipc.Subscriber) {
	if slices.Contains(topics, topicGames) {
		b.publishGames()
	}
	if slices.Contains(topics, topicArt) {
		b.publishArt()
	}
	if slices.Contains(topics, topicPads) {
		b.publishPads()
	}
	if slices.Contains(topics, colorscheme.Topic) {
		b.bus.Publish(colorscheme.Topic, b.scheme.State())
	}
}

func (b *Backend) routes() *ipc.Mux {
	mux := ipc.NewMux()
	mux.Handle("version", b.handleVersion)
	mux.Handle("ui.show", b.handleShow)
	mux.Handle("ui.close", b.handleClose)
	mux.Handle("ui.quit", b.handleQuit)
	mux.Handle("gamepad.listen", b.handleListen)
	mux.Handle("games.list", b.handleList)
	mux.Handle("games.save", b.handleSave)
	mux.Handle("games.import", b.handleImport)
	mux.Handle("games.hide", b.handleHide)
	mux.Handle("games.remove", b.handleRemove)
	mux.Handle("games.launch", b.handleLaunch)
	mux.Handle("games.stop", b.handleStop)
	mux.Handle("scan.folder", b.handleScan)
	mux.Handle("dialog.open", b.handleDialog)
	mux.Handle("art.setKey", b.handleArtKey)
	mux.Handle("art.search", b.handleArtSearch)
	mux.Handle("art.images", b.handleArtImages)
	mux.Handle("art.apply", b.handleArtApply)
	mux.Handle("art.clear", b.handleArtClear)
	mux.Handle("art.fetchMissing", b.handleArtFetchMissing)
	return mux
}

func (b *Backend) snapshot() map[string]any {
	return map[string]any{"games": b.library.List(), "running": b.runner.Running()}
}

func (b *Backend) publishGames() {
	b.publishing.Lock()
	defer b.publishing.Unlock()
	b.bus.Publish(topicGames, b.snapshot())
}

func (b *Backend) publishArt() {
	b.publishing.Lock()
	defer b.publishing.Unlock()
	b.bus.Publish(topicArt, b.art.status())
}

func (b *Backend) publishPads() {
	if b.pads == nil {
		return
	}
	b.publishing.Lock()
	defer b.publishing.Unlock()
	b.bus.Publish(topicPads, map[string]any{"pads": b.pads.Pads()})
}

// A game outlives a crash or logout of the app, so the time played is saved as it goes.
func (b *Backend) recordPlaytime(ctx context.Context) {
	ticker := time.NewTicker(playtimeInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			b.runner.Flush()
		}
	}
}

func (b *Backend) played(id string, seconds int64, ended bool) {
	if seconds > 0 {
		_ = b.library.Update(id, func(g *library.Game) { g.Playtime += seconds })
	}
	if ended || seconds > 0 {
		b.publishGames()
	}
	if ended {
		go b.keepAwake()
		b.quitIfIdle()
	}
}

func (b *Backend) keepAwake() {
	b.awake.Update(func() bool { return len(b.runner.Running()) > 0 })
}

func (b *Backend) setQuitWhenIdle(value bool) {
	b.mu.Lock()
	b.quitWhenIdle = value
	b.mu.Unlock()
}

func (b *Backend) quitIfIdle() {
	b.mu.Lock()
	idle := b.quitWhenIdle && len(b.runner.Running()) == 0
	b.mu.Unlock()
	if idle {
		b.quit()
	}
}

func (b *Backend) handleVersion(_ context.Context, w *ipc.ConnWriter, req ipc.Request, _ *ipc.Subscriber) {
	w.Respond(req.ID, map[string]any{"version": b.version, "apiVersion": APIVersion})
}

// handleListen opens the gamepads while the window is in use, and lets go of them for a game.
func (b *Backend) handleListen(_ context.Context, w *ipc.ConnWriter, req ipc.Request, _ *ipc.Subscriber) {
	if b.pads != nil {
		b.pads.Listen(req.GetOr("on", false), req.GetOr("stick", true))
	}
	w.Respond(req.ID, map[string]any{"ok": true})
}

func (b *Backend) handleShow(_ context.Context, w *ipc.ConnWriter, req ipc.Request, _ *ipc.Subscriber) {
	b.setQuitWhenIdle(false)
	b.bus.Publish(topicUI, map[string]any{"action": "show"})
	w.Respond(req.ID, map[string]any{"ok": true})
}

// handleClose runs when the window closes. With a game running the backend stays to record its playtime.
func (b *Backend) handleClose(_ context.Context, w *ipc.ConnWriter, req ipc.Request, _ *ipc.Subscriber) {
	b.setQuitWhenIdle(true)
	w.Respond(req.ID, map[string]any{"staying": len(b.runner.Running()) > 0})
	b.quitIfIdle()
}

func (b *Backend) handleQuit(_ context.Context, w *ipc.ConnWriter, req ipc.Request, _ *ipc.Subscriber) {
	w.Respond(req.ID, map[string]any{"ok": true})
	b.quit()
}
