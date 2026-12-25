package backend

import (
	"context"
	"errors"
	"fmt"
	"log/slog"

	"github.com/duxlabs-dev/dux-go/ipc"
	"github.com/duxlabs-dev/dux-go/ipc/params"

	"github.com/allanabiud/dux-games/core/internal/library"
	"github.com/allanabiud/dux-games/core/internal/saves"
)

var errRestoreWhilePlaying = errors.New("close the game before putting its saves back")

func (b *Backend) handleSavesFind(ctx context.Context, w *ipc.ConnWriter, req ipc.Request, _ *ipc.Subscriber) {
	game, err := b.library.Get(params.StringOpt(req.Params, "id", ""))
	if err != nil {
		respond(w, req, nil, err)
		return
	}
	report, err := b.saves.Find(ctx, game)
	if err != nil {
		respond(w, req, nil, err)
		return
	}
	respond(w, req, map[string]any{
		"entry": report.Entry, "by": report.By, "files": report.Files, "bytes": report.Bytes, "registry": report.Registry,
		"backups": report.Backups, "waiting": report.Waiting, "covered": report.Covered, "folders": report.Folders,
		"start": report.Start, "where": report.Where,
	}, nil)
}

func (b *Backend) handleSavesBackup(ctx context.Context, w *ipc.ConnWriter, req ipc.Request, _ *ipc.Subscriber) {
	game, err := b.library.Get(params.StringOpt(req.Params, "id", ""))
	if err != nil {
		respond(w, req, nil, err)
		return
	}
	made, err := b.saves.BackUp(ctx, game, b.savesKept())
	respond(w, req, map[string]any{"made": made}, err)
}

func (b *Backend) handleSavesRestore(ctx context.Context, w *ipc.ConnWriter, req ipc.Request, _ *ipc.Subscriber) {
	game, err := b.library.Get(params.StringOpt(req.Params, "id", ""))
	if err != nil {
		respond(w, req, nil, err)
		return
	}
	if _, running := b.runner.Running()[game.ID]; running {
		respond(w, req, nil, errRestoreWhilePlaying)
		return
	}
	restored, err := b.saves.Restore(ctx, game, params.StringOpt(req.Params, "file", ""), b.savesKept())
	respond(w, req, map[string]any{"files": restored}, err)
}

func (b *Backend) handleSavesSearch(ctx context.Context, w *ipc.ConnWriter, req ipc.Request, _ *ipc.Subscriber) {
	names, err := b.saves.Search(ctx, params.StringOpt(req.Params, "query", ""))
	respond(w, req, map[string]any{"names": names}, err)
}

func (b *Backend) handleSavesChoose(_ context.Context, w *ipc.ConnWriter, req ipc.Request, _ *ipc.Subscriber) {
	id := params.StringOpt(req.Params, "id", "")
	if _, err := b.library.Get(id); err != nil {
		respond(w, req, nil, err)
		return
	}
	respond(w, req, nil, b.saves.Choose(id, params.StringOpt(req.Params, "entry", "")))
}

func (b *Backend) handleSavesAddFolder(_ context.Context, w *ipc.ConnWriter, req ipc.Request, _ *ipc.Subscriber) {
	game, err := b.library.Get(params.StringOpt(req.Params, "id", ""))
	if err != nil {
		respond(w, req, nil, err)
		return
	}
	respond(w, req, nil, b.saves.AddFolder(game, params.StringOpt(req.Params, "path", "")))
}

func (b *Backend) handleSavesRemoveFolder(_ context.Context, w *ipc.ConnWriter, req ipc.Request, _ *ipc.Subscriber) {
	respond(w, req, nil, b.saves.RemoveFolder(params.StringOpt(req.Params, "id", ""), params.StringOpt(req.Params, "folder", "")))
}

func (b *Backend) handleSavesStatus(_ context.Context, w *ipc.ConnWriter, req ipc.Request, _ *ipc.Subscriber) {
	respond(w, req, map[string]any{"ready": b.saves.Ready()}, nil)
}

func (b *Backend) handleSavesBackupAll(ctx context.Context, w *ipc.ConnWriter, req ipc.Request, _ *ipc.Subscriber) {
	made, failed, err := b.saves.BackUpAll(ctx, b.library.List(), b.savesKept())
	respond(w, req, map[string]any{"made": made, "failed": failed}, err)
}

// handleSavesRestoreLatest puts back the newest backup of each game, after a restore brought them from elsewhere.
func (b *Backend) handleSavesRestoreLatest(ctx context.Context, w *ipc.ConnWriter, req ipc.Request, _ *ipc.Subscriber) {
	ids, _ := req.Params["ids"].([]any)
	running := b.runner.Running()
	restored := 0
	var errs []error
	for _, raw := range ids {
		id, _ := raw.(string)
		game, err := b.library.Get(id)
		if err != nil {
			continue
		}
		if _, playing := running[id]; playing {
			errs = append(errs, fmt.Errorf("%s: %w", game.Name, errRestoreWhilePlaying))
			continue
		}
		backups, err := b.saves.List(id)
		if err != nil || len(backups) == 0 {
			continue
		}
		if _, err := b.saves.Restore(ctx, game, backups[0].File, b.savesKept()); err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", game.Name, err))
			continue
		}
		restored++
	}
	respond(w, req, map[string]any{"restored": restored}, errors.Join(errs...))
}

func (b *Backend) handleSavesDelete(_ context.Context, w *ipc.ConnWriter, req ipc.Request, _ *ipc.Subscriber) {
	respond(w, req, nil, b.saves.Delete(params.StringOpt(req.Params, "id", ""), params.StringOpt(req.Params, "file", "")))
}

func (b *Backend) savesKept() int {
	return max(1, readSettings(b.settingsPath).SavesKept)
}

// backUpAfterPlay keeps the saves of a game that just ended, when the user wants that.
func (b *Backend) backUpAfterPlay(id string) {
	game, err := b.library.Get(id)
	if err != nil || game.Launcher != "" || !readSettings(b.settingsPath).BackUpSaves {
		return
	}
	if _, err := b.saves.BackUp(b.ctx, game, b.savesKept()); err != nil && !errors.Is(err, saves.ErrNoSaves) {
		slog.Warn("saves not backed up", "game", game.Name, "error", err)
	}
}

// backUpBeforeRemoving keeps the saves that are in a prefix about to be deleted. Only failing to save them stops it.
func (b *Backend) backUpBeforeRemoving(game library.Game) error {
	_, err := b.saves.BackUp(b.ctx, game, b.savesKept()+1)
	if err == nil || errors.Is(err, saves.ErrNoSaves) || errors.Is(err, saves.ErrNotSupported) {
		return nil
	}
	return errors.Join(errors.New("the saves could not be backed up, so the prefix is kept"), err)
}
