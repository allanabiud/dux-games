package backend

import (
	"context"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"time"

	"github.com/duxlabs-dev/dux-go/ipc"
	"github.com/duxlabs-dev/dux-go/ipc/params"

	"github.com/allanabiud/dux-games/core/internal/backup"
)

var (
	errBackupWhilePlaying = errors.New("close the game before restoring a backup")
	errBackingUp          = errors.New("a backup is being made")
)

var frequencies = map[string]time.Duration{"daily": 24 * time.Hour, "weekly": 7 * 24 * time.Hour, "monthly": 30 * 24 * time.Hour}

func (b *Backend) backupFolder() string {
	if folder := readSettings(b.settingsPath).BackupFolder; folder != "" {
		return folder
	}
	home, _ := os.UserHomeDir()
	return filepath.Join(home, "Backups", "Dux Games")
}

// makeBackup writes a backup into the backup folder. With the saves, every game's are backed up first, so it has the
// ones of now.
func (b *Backend) makeBackup(ctx context.Context, parts backup.Parts, auto bool) (string, error) {
	if !b.backingUp.TryLock() {
		return "", errBackingUp
	}
	defer b.backingUp.Unlock()
	if parts.Saves {
		if _, err := b.saves.BackUpAll(ctx, b.library.List(), b.savesKept()); err != nil {
			slog.Warn("some saves not backed up", "error", err)
		}
	}
	now := time.Now()
	dest := filepath.Join(b.backupFolder(), backup.Name(parts, auto, now))
	return dest, backup.Create(dest, b.dirs, parts, now)
}

// autoBackup makes a backup of everything when the last one is older than the user wants.
func (b *Backend) autoBackup() {
	settings := readSettings(b.settingsPath)
	every, ok := frequencies[settings.BackupFrequency]
	if !settings.AutoBackup || !ok || b.ctx.Err() != nil {
		return
	}
	folder := b.backupFolder()
	if due, err := backup.Due(folder, every, time.Now()); err != nil || !due {
		return
	}
	if _, err := b.makeBackup(b.ctx, backup.Everything, true); err != nil {
		if !errors.Is(err, errBackingUp) {
			slog.Warn("automatic backup failed", "folder", folder, "error", err)
		}
		return
	}
	if err := backup.Prune(folder, settings.BackupsKept); err != nil {
		slog.Warn("old backups not removed", "folder", folder, "error", err)
	}
}

func (b *Backend) handleBackupCreate(ctx context.Context, w *ipc.ConnWriter, req ipc.Request, _ *ipc.Subscriber) {
	parts := backup.Parts{App: params.BoolOpt(req.Params, "app", true), Saves: params.BoolOpt(req.Params, "saves", true)}
	dest, err := b.makeBackup(ctx, parts, false)
	respond(w, req, map[string]any{"path": dest}, err)
}

func (b *Backend) handleBackupList(_ context.Context, w *ipc.ConnWriter, req ipc.Request, _ *ipc.Subscriber) {
	folder := b.backupFolder()
	files, err := backup.List(folder)
	respond(w, req, map[string]any{"folder": folder, "backups": files}, err)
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
	respond(w, req, map[string]any{"games": result.Games, "app": result.Parts.App, "saves": result.Parts.Saves, "saved": b.withSaves(result.Saved)}, nil)
}

// withSaves are the games of the library, of those given, whose saves can be put back.
func (b *Backend) withSaves(ids []string) []string {
	var kept []string
	for _, g := range b.library.List() {
		if g.Launcher == "" && slices.Contains(ids, g.ID) {
			kept = append(kept, g.ID)
		}
	}
	return kept
}
