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

// uiSettings are the settings of the UI that matter without it too.
type uiSettings struct {
	TrayIcon string `json:"trayIcon"`
	SaveLogs bool   `json:"saveLogs"`
	// Empty for the app's own folders.
	PrefixesDir string `json:"prefixesDir"`
	RunnersDir  string `json:"runnersDir"`
	BackUpSaves bool   `json:"backUpSaves"`
	SavesKept   int    `json:"savesKept"`
	AutoBackup  bool   `json:"autoBackup"`
	// AutoBackupParts is what they hold: everything, app or saves.
	AutoBackupParts string `json:"autoBackupParts"`
	// BackupFrequency is daily, weekly or monthly.
	BackupFrequency string `json:"backupFrequency"`
	BackupsKept     int    `json:"backupsKept"`
	// Empty for ~/Backups/Dux Games.
	BackupFolder string `json:"backupFolder"`
	// RunnerUpdates downloads new builds for the latest runners in use.
	RunnerUpdates bool `json:"runnerUpdates"`
}

func readSettings(path string) uiSettings {
	stored := uiSettings{TrayIcon: trayPlaying, BackUpSaves: true, SavesKept: 5, AutoBackupParts: "everything", BackupFrequency: "weekly", BackupsKept: 5, RunnerUpdates: true}
	if data, err := os.ReadFile(path); err == nil {
		_ = json.Unmarshal(data, &stored)
	}
	return stored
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
	installing := b.compat.Installing()
	state := tray.State{Shown: mode == trayAlways || mode == trayPlaying && (len(running) > 0 || installing != "")}
	if state.Shown {
		state.Tip, state.Menu = b.trayMenu(running)
		if installing != "" && len(running) == 0 {
			state.Tip = "Downloading " + installing
		}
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
	if _, err := b.launch(id, nil); err != nil {
		log.Warnf("cannot start from the tray: %v", err)
		b.showWindow(id)
	}
}

func (b *Backend) handleTray(_ context.Context, w *ipc.ConnWriter, req ipc.Request, _ *ipc.Subscriber) {
	b.mu.Lock()
	b.window.trayMode = params.StringOpt(req.Params, "icon", trayPlaying)
	b.mu.Unlock()
	b.updateTray()
	w.Respond(req.ID, map[string]any{"ok": true})
}
