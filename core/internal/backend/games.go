package backend

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/allanabiud/dux-games/core/internal/install"
	"github.com/allanabiud/dux-games/core/internal/library"
	"github.com/allanabiud/dux-games/core/internal/runner"
	"github.com/allanabiud/dux-games/core/internal/scan"
	"github.com/duxlabs-dev/dux-go/ipc"
	"github.com/duxlabs-dev/dux-go/ipc/params"
	"github.com/duxlabs-dev/dux-go/paths"
	"github.com/duxlabs-dev/dux-go/portal"
	"github.com/godbus/dbus/v5"
)

func decode(p map[string]any, key string, out any) error {
	value, ok := p[key]
	if !ok {
		return errors.New("missing parameter " + key)
	}
	raw, err := json.Marshal(value)
	if err != nil {
		return err
	}
	return json.Unmarshal(raw, out)
}

func respond(w *ipc.ConnWriter, req ipc.Request, result map[string]any, err error) {
	if err != nil {
		w.RespondError(req.ID, err.Error())
		return
	}
	if result == nil {
		result = map[string]any{"ok": true}
	}
	w.Respond(req.ID, result)
}

func (b *Backend) handleList(_ context.Context, w *ipc.ConnWriter, req ipc.Request, _ *ipc.Subscriber) {
	w.Respond(req.ID, b.snapshot())
}

func (b *Backend) handleSave(_ context.Context, w *ipc.ConnWriter, req ipc.Request, _ *ipc.Subscriber) {
	var game library.Game
	if err := decode(req.Params, "game", &game); err != nil {
		respond(w, req, nil, err)
		return
	}
	picked := map[string]string{}
	if _, given := req.Params["art"]; given {
		if err := decode(req.Params, "art", &picked); err != nil {
			respond(w, req, nil, err)
			return
		}
	}
	for kind := range picked {
		if err := validKind(kind); err != nil {
			respond(w, req, nil, err)
			return
		}
	}
	isNew := game.ID == ""
	save := b.library.Save
	installed := isNew && params.BoolOpt(req.Params, "installed", false)
	if installed {
		save = b.saveInstalled
	}
	saved, err := save(game)
	if err != nil {
		respond(w, req, nil, err)
		return
	}
	b.saveArt(saved, isNew, picked, params.IntOpt(req.Params, "sgdbId", 0))
	b.publishGames()
	respond(w, req, map[string]any{"id": saved.ID}, nil)
}

// saveArt gets the artwork that was picked in the background, and for a new game also what was left open.
func (b *Backend) saveArt(game library.Game, isNew bool, picked map[string]string, sgdbID int) {
	if sgdbID != 0 {
		game.SgdbID = sgdbID
		_ = b.library.Update(game.ID, func(g *library.Game) { g.SgdbID = sgdbID })
	}
	for kind, url := range picked {
		if url == "" {
			_ = b.library.ClearArt(game.ID, kind)
		}
	}
	if b.art.api().Key != "" && (isNew || len(picked) > 0) {
		b.art.fetch(b.ctx, []artJob{{game: game, picked: picked, missing: isNew}})
	}
}

func (b *Backend) handleImport(_ context.Context, w *ipc.ConnWriter, req ipc.Request, _ *ipc.Subscriber) {
	var games []library.Game
	if err := decode(req.Params, "games", &games); err != nil {
		respond(w, req, nil, err)
		return
	}
	var ids []string
	failed := []string{}
	for _, game := range games {
		game.ID = ""
		saved, err := b.library.Save(game)
		if err != nil {
			failed = append(failed, game.Name+": "+err.Error())
			continue
		}
		ids = append(ids, saved.ID)
	}
	b.publishGames()
	b.art.fetchMissing(b.ctx, ids)
	respond(w, req, map[string]any{"added": len(ids), "failed": failed}, nil)
}

func (b *Backend) handleHide(_ context.Context, w *ipc.ConnWriter, req ipc.Request, _ *ipc.Subscriber) {
	hidden := params.BoolOpt(req.Params, "hidden", true)
	err := b.library.Update(params.StringOpt(req.Params, "id", ""), func(g *library.Game) { g.Hidden = hidden })
	b.publishGames()
	respond(w, req, nil, err)
}

func (b *Backend) handleFavorite(_ context.Context, w *ipc.ConnWriter, req ipc.Request, _ *ipc.Subscriber) {
	favorite := params.BoolOpt(req.Params, "favorite", true)
	err := b.library.Update(params.StringOpt(req.Params, "id", ""), func(g *library.Game) { g.Favorite = favorite })
	b.publishGames()
	respond(w, req, nil, err)
}

func (b *Backend) handleSetCollections(_ context.Context, w *ipc.ConnWriter, req ipc.Request, _ *ipc.Subscriber) {
	err := b.library.SetCollections(params.StringOpt(req.Params, "id", ""), params.StringSlice(req.Params, "names"))
	b.publishGames()
	respond(w, req, nil, err)
}

func (b *Backend) handleRenameCollection(_ context.Context, w *ipc.ConnWriter, req ipc.Request, _ *ipc.Subscriber) {
	err := b.library.RenameCollection(params.StringOpt(req.Params, "from", ""), params.StringOpt(req.Params, "to", ""))
	b.publishGames()
	respond(w, req, nil, err)
}

func (b *Backend) handleRemove(_ context.Context, w *ipc.ConnWriter, req ipc.Request, _ *ipc.Subscriber) {
	id := params.StringOpt(req.Params, "id", "")
	running := b.runner.Running()
	if _, is := running[id]; is {
		respond(w, req, nil, runner.ErrRunning)
		return
	}
	if _, is := running[toolKey(id)]; is {
		respond(w, req, nil, errToolRunning)
		return
	}
	game, err := b.library.Get(id)
	if err != nil {
		respond(w, req, nil, err)
		return
	}
	deletePrefix := params.BoolOpt(req.Params, "deletePrefix", false)
	if deletePrefix && !b.library.OwnsPrefix(id) {
		respond(w, req, nil, errors.New("the prefix was not made for this game alone, so it is not deleted"))
		return
	}
	err = b.library.Remove(id)
	if err == nil {
		err = b.runner.RemoveLogs(id)
	}
	b.publishGames()
	if err == nil && deletePrefix {
		err = os.RemoveAll(game.Prefix)
	}
	respond(w, req, nil, err)
}

func (b *Backend) handleLaunch(_ context.Context, w *ipc.ConnWriter, req ipc.Request, _ *ipc.Subscriber) {
	game, err := b.library.Get(params.StringOpt(req.Params, "id", ""))
	if err != nil {
		respond(w, req, nil, err)
		return
	}
	if params.BoolOpt(req.Params, "makeExecutable", false) {
		if err := makeExecutable(game.Exec); err != nil {
			respond(w, req, nil, err)
			return
		}
	}
	settingUp, err := b.launch(game.ID)
	if errors.Is(err, runner.ErrNotExecutable) {
		respond(w, req, map[string]any{"needsExecutable": true}, nil)
		return
	}
	respond(w, req, map[string]any{"settingUp": settingUp}, err)
}

// launch also tells whether a new prefix has to be filled first, during which there is nothing to see.
func (b *Backend) launch(id string) (settingUp bool, err error) {
	game, err := b.library.Get(id)
	if err != nil {
		return false, err
	}
	var command []string
	if _, is := b.runner.Running()[toolKey(id)]; is {
		return false, errToolRunning
	}
	if game.Platform == library.Windows {
		b.compat.UseFixes(&game)
		through, err := b.compat.Prepare(b.ctx, game)
		if err != nil {
			return false, err
		}
		command, game.Env, settingUp = through.Command, through.Env, through.New
	}
	wrap, err := runner.Wrap(game)
	if err != nil {
		return false, err
	}
	// Behind another command, the runner cannot tell that the game itself is not allowed to start.
	if len(command) == 0 && len(wrap) > 0 && !isExecutable(game.Exec) {
		return false, runner.ErrNotExecutable
	}
	if err := b.runner.Launch(game, append(wrap, command...)...); err != nil {
		return false, err
	}
	go b.keepAwake()
	_ = b.library.Update(id, func(g *library.Game) { g.LastPlayed = time.Now().Unix() })
	b.publishGames()
	return settingUp, nil
}

func isExecutable(path string) bool {
	info, err := os.Stat(path)
	return err != nil || info.Mode()&0o111 != 0
}

// handleLaunchTools tells which tools can be used for games here.
func (b *Backend) handleLaunchTools(_ context.Context, w *ipc.ConnWriter, req ipc.Request, _ *ipc.Subscriber) {
	w.Respond(req.ID, map[string]any{"installed": runner.Installed(), "vulkan": b.compat.HasVulkan()})
}

// handleFixes tells what Proton would do for a game as it stands in the dialog.
func (b *Backend) handleFixes(_ context.Context, w *ipc.ConnWriter, req ipc.Request, _ *ipc.Subscriber) {
	fixes, proton := b.compat.Fixes(library.Game{
		Name:   params.StringOpt(req.Params, "name", ""),
		Exec:   params.StringOpt(req.Params, "exec", ""),
		Runner: params.StringOpt(req.Params, "runner", ""),
	})
	w.Respond(req.ID, map[string]any{"fixes": fixes, "proton": proton})
}

func makeExecutable(path string) error {
	info, err := os.Stat(path)
	if err != nil {
		return err
	}
	return os.Chmod(path, info.Mode().Perm()|0o100)
}

func (b *Backend) handleStop(_ context.Context, w *ipc.ConnWriter, req ipc.Request, _ *ipc.Subscriber) {
	id := params.StringOpt(req.Params, "id", "")
	b.additionStopped(id)
	err := b.runner.Stop(id, params.BoolOpt(req.Params, "force", false))
	respond(w, req, nil, err)
}

// importSource is a place games were looked for in, and how many it had.
type importSource struct {
	Kind  string `json:"kind"`
	Path  string `json:"path"`
	Error string `json:"error"`
	New   int    `json:"new"`
	Known int    `json:"known"`
}

// handleScan looks through every folder it can read, so that an unplugged drive doesn't keep the others from being scanned.
func (b *Backend) handleScan(_ context.Context, w *ipc.ConnWriter, req ipc.Request, _ *ipc.Subscriber) {
	inLibrary := map[string]bool{}
	for _, game := range b.library.List() {
		inLibrary[game.Exec] = true
	}
	sources := []importSource{}
	found := []scan.Found{}
	seen := map[string]bool{}
	for _, path := range params.StringSlice(req.Params, "folders") {
		dir, games, err := scanFolder(path)
		if slices.ContainsFunc(sources, func(s importSource) bool { return s.Path == dir }) {
			continue
		}
		source := importSource{Kind: "folder", Path: dir}
		if err != nil {
			source.Error = err.Error()
		}
		for _, game := range games {
			// Folders can lie inside each other.
			if seen[game.Exec] {
				continue
			}
			seen[game.Exec] = true
			// A game counts as known whichever of its launchers it was added with.
			if slices.ContainsFunc(game.Alternatives, func(path string) bool { return inLibrary[path] }) {
				source.Known++
				continue
			}
			source.New++
			found = append(found, game)
		}
		sources = append(sources, source)
	}
	respond(w, req, map[string]any{"sources": sources, "found": found}, nil)
}

func scanFolder(path string) (string, []scan.Found, error) {
	dir, err := paths.ExpandPath(path)
	if err != nil {
		return path, nil, err
	}
	if !filepath.IsAbs(dir) {
		return dir, nil, errors.New(dir + ": not a full path")
	}
	found, err := scan.Folder(dir)
	if err != nil {
		return dir, nil, err
	}
	found = append(found, install.WindowsGames(dir, found)...)
	slices.SortStableFunc(found, func(a, b scan.Found) int {
		return strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name))
	})
	return dir, found, nil
}

// handleDialog answers when the user is done with the desktop's file chooser.
func (b *Backend) handleDialog(ctx context.Context, w *ipc.ConnWriter, req ipc.Request, _ *ipc.Subscriber) {
	conn, err := dbus.ConnectSessionBus()
	if err != nil {
		respond(w, req, nil, err)
		return
	}
	defer conn.Close()
	picked, err := pickPath(ctx, conn, params.StringOpt(req.Params, "title", ""), params.StringOpt(req.Params, "dir", ""), params.BoolOpt(req.Params, "folder", false))
	switch {
	case errors.Is(err, portal.ErrCancelled):
		respond(w, req, map[string]any{"path": ""}, nil)
	case errors.Is(err, portal.ErrNoPortal):
		respond(w, req, nil, errors.New("no file chooser is available, type the path instead"))
	default:
		respond(w, req, map[string]any{"path": picked}, err)
	}
}
