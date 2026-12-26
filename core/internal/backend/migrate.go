package backend

import (
	"context"
	"errors"
	"slices"
	"strings"

	"github.com/allanabiud/dux-games/core/internal/backup"
	"github.com/allanabiud/dux-games/core/internal/compat"
	"github.com/allanabiud/dux-games/core/internal/library"
	"github.com/duxlabs-dev/dux-go/ipc"
	"github.com/duxlabs-dev/dux-go/ipc/params"
)

var errUnknownRunner = errors.New("that runner is not installed")

func migrateKind(req ipc.Request) (string, error) {
	kind := params.StringOpt(req.Params, "kind", "")
	if kind != library.MoveInstall && kind != library.MovePrefix {
		return "", errors.New("unknown kind of migration")
	}
	return kind, nil
}

func (b *Backend) handleMigrateFolders(_ context.Context, w *ipc.ConnWriter, req ipc.Request, _ *ipc.Subscriber) {
	kind, err := migrateKind(req)
	if err != nil {
		respond(w, req, nil, err)
		return
	}
	games := b.library.List()
	respond(w, req, map[string]any{"folders": library.Folders(games, kind), "missing": library.Missing(games, kind)}, nil)
}

func (b *Backend) handleMigratePreview(_ context.Context, w *ipc.ConnWriter, req ipc.Request, _ *ipc.Subscriber) {
	kind, err := migrateKind(req)
	if err != nil {
		respond(w, req, nil, err)
		return
	}
	from, to := params.StringOpt(req.Params, "from", ""), params.StringOpt(req.Params, "to", "")
	respond(w, req, map[string]any{"games": library.Moves(b.library.List(), kind, from, to)}, nil)
}

// The library is backed up first, so a migration can be undone by restoring it.
func (b *Backend) handleMigrateApply(ctx context.Context, w *ipc.ConnWriter, req ipc.Request, _ *ipc.Subscriber) {
	if _, _, err := b.makeBackup(ctx, backup.Parts{App: true}, false); err != nil {
		respond(w, req, nil, err)
		return
	}
	ids := params.StringSlice(req.Params, "ids")
	moved, err := b.library.Migrate(ids, params.StringOpt(req.Params, "from", ""), params.StringOpt(req.Params, "to", ""))
	b.publishGames()
	respond(w, req, map[string]any{"moved": moved}, err)
}

func (b *Backend) handleMigrateRunner(ctx context.Context, w *ipc.ConnWriter, req ipc.Request, _ *ipc.Subscriber) {
	to := params.StringOpt(req.Params, "to", "")
	known := to == "" || strings.HasPrefix(to, "latest:") || slices.ContainsFunc(b.compat.List(), func(r compat.Runner) bool { return r.ID == to })
	if !known {
		respond(w, req, nil, errUnknownRunner)
		return
	}
	if _, _, err := b.makeBackup(ctx, backup.Parts{App: true}, false); err != nil {
		respond(w, req, nil, err)
		return
	}
	moved, err := b.library.SetRunner(params.StringSlice(req.Params, "ids"), to)
	b.publishGames()
	respond(w, req, map[string]any{"moved": moved}, err)
}
