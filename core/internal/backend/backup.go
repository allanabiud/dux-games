package backend

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"time"

	"github.com/duxlabs-dev/dux-go/atomicfile"
	"github.com/duxlabs-dev/dux-go/ipc"
	"github.com/duxlabs-dev/dux-go/ipc/params"

	"github.com/allanabiud/dux-games/core/internal/backup"
	"github.com/allanabiud/dux-games/core/internal/saves"
)

var (
	errBackupWhilePlaying = errors.New("close the game before restoring a backup")
	errBackingUp          = errors.New("a backup is being made")
)

// autoStatus is how the last automatic backup went, for the backups page.
type autoStatus struct {
	At    time.Time `json:"at"`
	File  string    `json:"file,omitempty"`
	Error string    `json:"error,omitempty"`
	// Failed are the games whose saves were left out.
	Failed []saves.Failure `json:"failed,omitempty"`
}

var autoParts = map[string]backup.Parts{
	"everything": backup.Everything,
	"app":        {App: true},
	"saves":      {Saves: true},
}

var frequencies = map[string]time.Duration{"daily": 24 * time.Hour, "weekly": 7 * 24 * time.Hour, "monthly": 30 * 24 * time.Hour}

func (b *Backend) backupFolder() string {
	if folder := readSettings(b.settingsPath).BackupFolder; folder != "" {
		return folder
	}
	home, _ := os.UserHomeDir()
	return filepath.Join(home, "Backups", "Dux Games")
}

// backupState is what the window shows of a backup being made. Ended is only in the message that says it finished.
type backupState struct {
	Running bool `json:"running"`
	Auto    bool `json:"auto"`
	// What is everything, app, saves, or gameSaves for the saves kept with each game.
	What    string `json:"what"`
	Done    int    `json:"done"`
	Total   int    `json:"total"`
	Writing bool   `json:"writing,omitempty"`
	Ended   bool   `json:"ended,omitempty"`
	File    string `json:"file,omitempty"`
	Failed  int    `json:"failed,omitempty"`
	Error   string `json:"error,omitempty"`
}

func (b *Backend) publishBackup(state backupState) {
	b.mu.Lock()
	b.backupNow = state
	b.backupNow.Ended = false
	b.mu.Unlock()
	b.bus.Publish(topicBackup, state)
}

func backupWhat(parts backup.Parts) string {
	switch {
	case !parts.Saves:
		return "app"
	case !parts.App:
		return "saves"
	}
	return "everything"
}

// backUpAllSaves backs up each game's saves, telling the window how far it got.
func (b *Backend) backUpAllSaves(ctx context.Context, state backupState, kind string) (int, []saves.Failure, error) {
	return b.saves.BackUpAll(ctx, b.library.List(), kind, b.savesKept(), func(done, total int) {
		state.Done, state.Total = done, total
		b.publishBackup(state)
	})
}

// makeBackup writes a backup into the backup folder. With the saves, every game's are backed up first, so it has the
// ones of now; the games it could not back up are left out and returned. Only those with saves are shown while they
// are made, the others take no time.
func (b *Backend) makeBackup(ctx context.Context, parts backup.Parts, auto bool) (dest string, failed []saves.Failure, err error) {
	if !b.backingUp.TryLock() {
		return "", nil, errBackingUp
	}
	defer b.backingUp.Unlock()
	state := backupState{Running: true, Auto: auto, What: backupWhat(parts)}
	if parts.Saves {
		b.publishBackup(state)
		defer func() {
			ended := backupState{Auto: auto, What: state.What, Ended: true, File: dest, Failed: len(failed)}
			if err != nil {
				ended.Error = err.Error()
			}
			b.publishBackup(ended)
		}()
	}
	failed = []saves.Failure{}
	if parts.Saves {
		kind := saves.KindYou
		if auto {
			kind = saves.KindAuto
		}
		var savesErr error
		if _, failed, savesErr = b.backUpAllSaves(ctx, state, kind); savesErr != nil {
			// The backups of saves made before still go in.
			failed = []saves.Failure{{Error: savesErr.Error()}}
		}
		state.Writing = true
		b.publishBackup(state)
	}
	now := time.Now()
	dest = filepath.Join(b.backupFolder(), backup.Name(parts, auto, now))
	return dest, failed, backup.Create(dest, b.dirs, parts, now)
}

// autoBackup makes a backup of everything when the last one is older than the user wants, and keeps how it went.
func (b *Backend) autoBackup() {
	settings := readSettings(b.settingsPath)
	every, ok := frequencies[settings.BackupFrequency]
	parts, known := autoParts[settings.AutoBackupParts]
	if !settings.AutoBackup || !ok || !known || b.ctx.Err() != nil {
		return
	}
	folder := b.backupFolder()
	due, err := backup.Due(folder, every, time.Now())
	if err == nil && !due {
		return
	}
	status := autoStatus{At: time.Now()}
	if err == nil {
		status.File, status.Failed, err = b.makeBackup(b.ctx, parts, true)
	}
	if errors.Is(err, errBackingUp) {
		return
	}
	if err == nil {
		err = backup.Prune(folder, settings.BackupsKept)
	}
	if err != nil {
		status.Error = err.Error()
		slog.Warn("automatic backup failed", "folder", folder, "error", err)
	}
	b.writeAutoStatus(status)
}

func (b *Backend) autoStatusPath() string { return filepath.Join(b.stateDir, "auto-backup.json") }

func (b *Backend) writeAutoStatus(status autoStatus) {
	data, err := json.Marshal(status)
	if err == nil {
		err = atomicfile.WriteFileMkdir(b.autoStatusPath(), data, 0o600, 0o700)
	}
	if err != nil {
		slog.Warn("automatic backup status not kept", "error", err)
	}
}

func (b *Backend) readAutoStatus() *autoStatus {
	data, err := os.ReadFile(b.autoStatusPath())
	if err != nil {
		return nil
	}
	var status autoStatus
	if json.Unmarshal(data, &status) != nil {
		return nil
	}
	return &status
}

func (b *Backend) handleBackupCreate(ctx context.Context, w *ipc.ConnWriter, req ipc.Request, _ *ipc.Subscriber) {
	parts := backup.Parts{App: params.BoolOpt(req.Params, "app", true), Saves: params.BoolOpt(req.Params, "saves", true)}
	dest, failed, err := b.makeBackup(ctx, parts, false)
	respond(w, req, map[string]any{"path": dest, "failed": failed}, err)
}

func (b *Backend) handleBackupList(_ context.Context, w *ipc.ConnWriter, req ipc.Request, _ *ipc.Subscriber) {
	folder := b.backupFolder()
	files, err := backup.List(folder)
	result := map[string]any{"folder": folder, "backups": files, "last": b.readAutoStatus()}
	if err != nil {
		result["backups"], result["folderError"] = []backup.File{}, err.Error()
	}
	respond(w, req, result, nil)
}

func (b *Backend) handleBackupDelete(_ context.Context, w *ipc.ConnWriter, req ipc.Request, _ *ipc.Subscriber) {
	respond(w, req, nil, backup.Delete(b.backupFolder(), params.StringOpt(req.Params, "name", "")))
}

func (b *Backend) handleBackupRestore(_ context.Context, w *ipc.ConnWriter, req ipc.Request, _ *ipc.Subscriber) {
	src := params.StringOpt(req.Params, "path", "")
	parts, _, err := backup.Inspect(src)
	if err != nil {
		respond(w, req, nil, err)
		return
	}
	if parts.App && len(b.runner.Running()) > 0 {
		respond(w, req, nil, errBackupWhilePlaying)
		return
	}
	var result backup.Result
	switch {
	case parts.App:
		err = b.library.ReplaceWith(func() (err error) {
			result, err = backup.Restore(src, b.dirs)
			return err
		})
		b.publishGames()
		b.publishArt()
		b.publishRunners()
	default:
		result, err = backup.Restore(src, b.dirs)
	}
	if err != nil {
		respond(w, req, nil, err)
		return
	}
	if result.Parts.Saves {
		if err := b.saves.Rematch(); err != nil {
			slog.Warn("save matches not forgotten", "error", err)
		}
	}
	respond(w, req, map[string]any{"games": result.Games, "app": result.Parts.App, "saves": result.Parts.Saves, "saved": b.withSaves(result.Saved)}, nil)
}

// broughtSaves is a backup of a game's saves that a restore brought.
type broughtSaves struct {
	ID   string `json:"id"`
	File string `json:"file"`
}

// withSaves are the games of the library, of those given, whose saves can be put back, each with its backup.
func (b *Backend) withSaves(saved map[string]string) []broughtSaves {
	kept := []broughtSaves{}
	for _, g := range b.library.List() {
		if file, ok := saved[g.ID]; ok && g.Launcher == "" {
			kept = append(kept, broughtSaves{ID: g.ID, File: file})
		}
	}
	return kept
}
