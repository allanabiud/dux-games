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
	"github.com/allanabiud/dux-games/core/internal/backup"
	"github.com/allanabiud/dux-games/core/internal/compat"
	"github.com/allanabiud/dux-games/core/internal/gamepad"
	"github.com/allanabiud/dux-games/core/internal/launchers"
	"github.com/allanabiud/dux-games/core/internal/library"
	"github.com/allanabiud/dux-games/core/internal/osrelease"
	"github.com/allanabiud/dux-games/core/internal/runner"
	"github.com/allanabiud/dux-games/core/internal/saves"
	"github.com/allanabiud/dux-games/core/internal/tray"
	"github.com/duxlabs-dev/dux-go/colorscheme"
	"github.com/duxlabs-dev/dux-go/ipc"
	"github.com/duxlabs-dev/dux-go/log"
	"github.com/duxlabs-dev/dux-go/paths"
)

const (
	APIVersion = 1

	topicUI         = "ui"
	topicGames      = "games"
	topicArt        = "art"
	topicPads       = "gamepads"
	topicPress      = "gamepad"
	topicRunners    = "runners"
	topicDownloads  = "downloads"
	topicInstall    = "install"
	topicComponents = "components"
	topicBackup     = "backup"
	// topicQuickEnd tells of a game that ended right after it started, which most likely failed to.
	topicQuickEnd = "quickEnd"

	playtimeInterval = time.Minute

	appName = "Dux Games"
)

type Backend struct {
	version string
	bus     *ipc.EventBus
	server  *ipc.Server
	done    chan error
	// playing wakes the playtime recorder when a game starts.
	playing chan struct{}
	ctx     context.Context

	library *library.Library
	runner  *runner.Runner
	compat  *compat.Manager
	art     *artwork
	scheme  *colorscheme.Watcher
	pads    *gamepad.Watcher
	awake   *awake.Keeper
	setup   *setup

	// publishing keeps snapshots in order when several goroutines report a change.
	publishing sync.Mutex
	// backingUp is held while a backup is made, so two never write at once.
	backingUp sync.Mutex

	// trayOrder does the same for the tray.
	trayOrder sync.Mutex

	adding   adding
	stateDir string
	// dirs are what a backup keeps.
	dirs         backup.Dirs
	saves        *saves.Manager
	settingsPath string

	mu     sync.Mutex
	window window
	// backupNow is the backup being made, or how the last one ended.
	backupNow     backupState
	launcherGames launcherGames
	// steamList is held while Steam's list of games is changed.
	steamList sync.Mutex
	// foundArt is the launchers' artwork of the games the last scan found, by program and launcher.
	foundArt map[string]map[string]string
	tray     *tray.Tray
	quit     func()
	// installing is the Proton build the tray knows about.
	installing string
	// retiring has the build each latest runner's download takes the place of, by the name of the download.
	retiring map[string]string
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
	cacheDir, err := app.CacheDir()
	if err != nil {
		return nil, err
	}
	lib, err := library.Open(dataDir)
	if err != nil {
		return nil, err
	}

	settings := filepath.Join(configDir, "ui-settings.json")
	b := &Backend{
		version:  version,
		bus:      ipc.NewEventBus(),
		done:     make(chan error, 1),
		playing:  make(chan struct{}, 1),
		ctx:      ctx,
		library:  lib,
		awake:    awake.New(appName),
		retiring: map[string]string{},
		window:   window{open: make(chan string, 1), trayMode: readSettings(settings).TrayIcon},
		quit:     func() { _ = syscall.Kill(os.Getpid(), syscall.SIGTERM) },
	}
	b.compat = compat.NewManager(dataDir, cacheDir, configDir, b.publishRunners, b.downloadsChanged)
	b.compat.Folder = func() string { return readSettings(settings).RunnersDir }
	b.compat.Clean()
	lib.PrefixDir = func() string { return readSettings(settings).PrefixesDir }
	b.setup = newSetup(filepath.Join(stateDir, "install.json"), filepath.Join(cacheDir, "license.txt"))
	b.stateDir = stateDir
	b.dirs = backup.Dirs{Data: dataDir, Config: configDir}
	b.saves = saves.New(dataDir, cacheDir)
	b.settingsPath = settings
	b.runner = runner.New(stateDir, b.played)
	b.runner.SaveLogs = func() bool { return readSettings(settings).SaveLogs }
	b.art = newArtwork(filepath.Join(configDir, "steamgriddb-key"), lib, b.publishGames, b.publishArt)
	b.server = ipc.NewServer(ipc.Config{
		AppName:                appID,
		APIVersion:             APIVersion,
		Capabilities:           []string{"subscribe", topicUI, topicGames, topicArt, topicPads, topicPress, topicRunners, topicDownloads, topicInstall, topicComponents, colorscheme.Topic},
		DefaultSubscribeTopics: []string{topicUI},
		Bus:                    b.bus,
		OnSubscribe:            b.replayState,
	}, b.routes().ServeIPC)

	if err := b.server.Listen(); err != nil {
		return nil, err
	}
	b.scheme = colorscheme.New(func(s colorscheme.State) { b.bus.Publish(colorscheme.Topic, s) })
	b.pads, err = gamepad.New(func(p gamepad.Press) {
		b.awake.Touch()
		b.bus.Publish(topicPress, p)
	}, b.publishPads)
	if err != nil {
		log.Warnf("gamepads are not available: %v", err)
	}
	b.runner.Resume()
	b.resumeSetup()
	go b.keepAwake()
	go b.startTray(appName)
	go func() { b.done <- b.server.Serve(ctx) }()
	go b.recordPlaytime(ctx)
	go pruneCache(filepath.Join(cacheDir, "imagecache"), time.Now())
	go b.updateSteam()
	// A minute in, so the window opens first.
	time.AfterFunc(time.Minute, func() {
		b.autoBackup()
		b.autoUpdateRunners()
	})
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
	b.mu.Lock()
	if b.tray != nil {
		b.tray.Close()
	}
	b.mu.Unlock()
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
	if slices.Contains(topics, topicDownloads) {
		b.publishDownloads("")
	}
	if slices.Contains(topics, topicInstall) {
		b.publishSetup()
	}
	if slices.Contains(topics, topicComponents) {
		b.publishAddition()
	}
	if slices.Contains(topics, topicRunners) {
		b.publishRunners()
	}
	if slices.Contains(topics, topicBackup) {
		b.mu.Lock()
		state := b.backupNow
		b.mu.Unlock()
		b.bus.Publish(topicBackup, state)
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
	mux.Handle("ui.wait", b.handleWait)
	mux.Handle("ui.tray", b.handleTray)
	mux.Handle("ui.quit", b.handleQuit)
	mux.Handle("gamepad.listen", b.handleListen)
	mux.Handle("games.list", b.handleList)
	mux.Handle("games.save", b.handleSave)
	mux.Handle("games.import", b.handleImport)
	mux.Handle("games.hide", b.handleHide)
	mux.Handle("games.favorite", b.handleFavorite)
	mux.Handle("games.setCollections", b.handleSetCollections)
	mux.Handle("collections.rename", b.handleRenameCollection)
	mux.Handle("games.remove", b.handleRemove)
	mux.Handle("games.deletePrefix", b.handleDeletePrefix)
	mux.Handle("games.launch", b.handleLaunch)
	mux.Handle("games.stop", b.handleStop)
	mux.Handle("games.log", b.handleLog)
	mux.Handle("steam.add", b.handleSteamAdd)
	mux.Handle("steam.remove", b.handleSteamRemove)
	mux.Handle("games.components", b.handleComponents)
	mux.Handle("games.addComponents", b.handleAddComponents)
	mux.Handle("games.fixes", b.handleFixes)
	mux.Handle("games.launchTools", b.handleLaunchTools)
	mux.Handle("games.tool", b.handleTool)
	mux.Handle("install.inspect", b.handleInspect)
	mux.Handle("install.license", b.handleLicense)
	mux.Handle("install.start", b.handleInstall)
	mux.Handle("install.stop", b.handleInstallStop)
	mux.Handle("install.discard", b.handleInstallDiscard)
	mux.Handle("migrate.folders", b.handleMigrateFolders)
	mux.Handle("migrate.preview", b.handleMigratePreview)
	mux.Handle("migrate.apply", b.handleMigrateApply)
	mux.Handle("migrate.runner", b.handleMigrateRunner)
	mux.Handle("runners.list", b.handleRunners)
	mux.Handle("runners.available", b.handleRunnersAvailable)
	mux.Handle("runners.install", b.handleRunnerInstall)
	mux.Handle("runners.pause", b.handleRunnerPause)
	mux.Handle("runners.cancel", b.handleRunnerCancel)
	mux.Handle("runners.setDefault", b.handleRunnerDefault)
	mux.Handle("runners.remove", b.handleRunnerRemove)
	mux.Handle("runners.updateLatest", b.handleRunnerUpdateLatest)
	mux.Handle("runners.getDXVK", b.handleGetDXVK)
	mux.Handle("runners.removeDXVK", b.handleRemoveDXVK)
	mux.Handle("import.scan", b.handleScan)
	mux.Handle("import.playtime", b.handlePlaytime)
	mux.Handle("dialog.open", b.handleDialog)
	mux.Handle("files.dropped", b.handleDropped)
	mux.Handle("backup.create", b.handleBackupCreate)
	mux.Handle("backup.restore", b.handleBackupRestore)
	mux.Handle("backup.list", b.handleBackupList)
	mux.Handle("backup.delete", b.handleBackupDelete)
	mux.Handle("saves.status", b.handleSavesStatus)
	mux.Handle("saves.find", b.handleSavesFind)
	mux.Handle("saves.backup", b.handleSavesBackup)
	mux.Handle("saves.restore", b.handleSavesRestore)
	mux.Handle("saves.search", b.handleSavesSearch)
	mux.Handle("saves.choose", b.handleSavesChoose)
	mux.Handle("saves.addFolder", b.handleSavesAddFolder)
	mux.Handle("saves.removeFolder", b.handleSavesRemoveFolder)
	mux.Handle("saves.backupAll", b.handleSavesBackupAll)
	mux.Handle("saves.putBack", b.handleSavesPutBack)
	mux.Handle("saves.delete", b.handleSavesDelete)
	mux.Handle("art.setKey", b.handleArtKey)
	mux.Handle("art.search", b.handleArtSearch)
	mux.Handle("art.suggest", b.handleArtSuggest)
	mux.Handle("art.images", b.handleArtImages)
	mux.Handle("art.apply", b.handleArtApply)
	mux.Handle("art.clear", b.handleArtClear)
	mux.Handle("art.fetchMissing", b.handleArtFetchMissing)
	return mux
}

type listedGame struct {
	library.Game
	Logs string `json:"logs,omitempty"`
	// HasPrefix is false until the game or a tool was started once.
	HasPrefix bool `json:"hasPrefix,omitempty"`
	// SharingPrefix names the other games that use the prefix, which deleting it takes from them too.
	SharingPrefix []string `json:"sharingPrefix,omitempty"`
	InSteam       bool     `json:"inSteam,omitempty"`
	// SteamOutdated is set when the name, artwork or program in Steam is not the game's any more.
	SteamOutdated bool `json:"steamOutdated,omitempty"`
	// Gone is set when the game's files or its launcher's entry are not there any more.
	Gone bool `json:"gone,omitempty"`
}

func names(games []library.Game) []string {
	out := make([]string, 0, len(games))
	for _, g := range games {
		out = append(out, g.Name)
	}
	return out
}

func (b *Backend) snapshot() map[string]any {
	games, logs, inSteam, program := []listedGame{}, b.runner.LogDirs(), launchers.InSteam(), ownProgram()
	list := b.library.List()
	gone := b.goneGames(list)
	for _, game := range list {
		entry, listed := inSteam[game.ID]
		games = append(games, listedGame{
			Game:          game,
			Logs:          logs[game.ID],
			HasPrefix:     game.Prefix != "" && compat.IsPrefix(game.Prefix),
			SharingPrefix: names(b.library.SharingPrefix(game.ID)),
			InSteam:       listed,
			SteamOutdated: listed && entry.Outdated(game, program),
			Gone:          gone[game.ID],
		})
	}
	return map[string]any{"games": games, "running": b.runner.Running(), "steam": launchers.HasSteam()}
}

func (b *Backend) publishGames() {
	b.publishing.Lock()
	defer b.publishing.Unlock()
	b.bus.Publish(topicGames, b.snapshot())
	go b.updateTray()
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
	b.bus.Publish(topicPads, map[string]any{"pads": b.pads.Pads(), "rules": gamepad.RulesPackage(osrelease.Path)})
}

// A game outlives a crash or logout of the app, so the time played is saved as it goes. Without a game it sleeps.
func (b *Backend) recordPlaytime(ctx context.Context) {
	for {
		if len(b.runner.Running()) == 0 {
			select {
			case <-ctx.Done():
				return
			case <-b.playing:
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(playtimeInterval):
			b.runner.Flush()
		}
	}
}

const quickEnd = 10 * time.Second

func (b *Backend) played(id string, seconds int64, ended bool) {
	if seconds > 0 {
		_ = b.library.Update(id, func(g *library.Game) { g.Playtime += seconds })
	}
	if ran := b.runner.Ran(id); ended && ran < quickEnd {
		b.bus.Publish(topicQuickEnd, map[string]any{"id": id, "seconds": int(ran.Seconds())})
	}
	if ended || seconds > 0 {
		b.publishGames()
	}
	if ended {
		b.setupEnded(id)
		go func() {
			b.backUpAfterPlay(id)
			b.autoBackup()
			b.autoUpdateRunners()
		}()
		go b.keepAwake()
		b.idle(id)
		go b.updateSteam()
	}
}

func (b *Backend) keepAwake() {
	b.awake.Update(func() bool { return len(b.runner.Running()) > 0 })
}

func (b *Backend) handleVersion(_ context.Context, w *ipc.ConnWriter, req ipc.Request, _ *ipc.Subscriber) {
	w.Respond(req.ID, map[string]any{"version": b.version, "apiVersion": APIVersion})
}

// handleListen opens the gamepads while the window is in use, and lets go of them for a game.
func (b *Backend) handleListen(_ context.Context, w *ipc.ConnWriter, req ipc.Request, _ *ipc.Subscriber) {
	if b.pads != nil {
		b.pads.Listen(req.GetOr("on", false))
	}
	w.Respond(req.ID, map[string]any{"ok": true})
}
