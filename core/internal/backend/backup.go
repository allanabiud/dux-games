package backend

import (
	"context"
	"errors"
	"time"

	"github.com/duxlabs-dev/dux-go/ipc"
	"github.com/duxlabs-dev/dux-go/ipc/params"

	"github.com/allanabiud/dux-games/core/internal/backup"
)

var errBackupWhilePlaying = errors.New("close the game before restoring a backup")

func (b *Backend) handleBackupCreate(_ context.Context, w *ipc.ConnWriter, req ipc.Request, _ *ipc.Subscriber) {
	dest := params.StringOpt(req.Params, "path", "")
	if dest == "" {
		respond(w, req, nil, errors.New("no file to save the backup in"))
		return
	}
	respond(w, req, nil, backup.Create(dest, b.dirs, time.Now()))
}

func (b *Backend) handleBackupRestore(_ context.Context, w *ipc.ConnWriter, req ipc.Request, _ *ipc.Subscriber) {
	if len(b.runner.Running()) > 0 {
		respond(w, req, nil, errBackupWhilePlaying)
		return
	}
	var count int
	err := b.library.ReplaceWith(func() (err error) {
		count, err = backup.Restore(params.StringOpt(req.Params, "path", ""), b.dirs)
		return err
	})
	b.publishGames()
	b.publishArt()
	b.publishRunners()
	if err != nil {
		respond(w, req, nil, err)
		return
	}
	respond(w, req, map[string]any{"games": count}, nil)
}
