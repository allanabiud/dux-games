package backend

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/allanabiud/dux-games/core/internal/compat"
	"github.com/allanabiud/dux-games/core/internal/install"
	"github.com/allanabiud/dux-games/core/internal/launchers"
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
	var games []struct {
		library.Game
		// From is the launcher that counted the playtime.
		From string `json:"from"`
	}
	if err := decode(req.Params, "games", &games); err != nil {
		respond(w, req, nil, err)
		return
	}
	// Windows games can leave the runner of the launcher they came from for the default one.
	ownRunner := params.BoolOpt(req.Params, "ownRunner", false)
	var ids []string
	failed := []string{}
	for _, game := range games {
		if ownRunner && game.Platform == library.Windows {
			game.Runner = ""
		}
		b.mu.Lock()
		art := b.foundArt[game.Exec+game.Launcher]
		b.mu.Unlock()
		game.ID, game.Art = "", nil
		saved, err := b.library.Save(game.Game)
		if err == nil && game.From != "" {
			err = b.library.AddPlaytime(saved.ID, game.From, game.Playtime, game.LastPlayed)
		}
		if err != nil {
			failed = append(failed, game.Name+": "+err.Error())
			continue
		}
		b.art.takeOver(saved, art)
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
	if deletePrefix {
		if err := b.prefixDeletable(game, params.BoolOpt(req.Params, "backUp", true)); err != nil {
			respond(w, req, nil, err)
			return
		}
	}
	_, listed := launchers.InSteam()[id]
	leftInSteam := listed && launchers.RemoveFromSteam(id) != nil
	err = b.library.Remove(id)
	b.saves.Forget(id)
	if err == nil {
		err = b.runner.RemoveLogs(id)
	}
	b.publishGames()
	if err == nil && deletePrefix {
		err = removePrefix(game.Prefix)
	}
	respond(w, req, map[string]any{"leftInSteam": leftInSteam}, err)
}

// handleDeletePrefix deletes a Windows game's prefix and keeps the game, so the next start makes a new one.
func (b *Backend) handleDeletePrefix(_ context.Context, w *ipc.ConnWriter, req ipc.Request, _ *ipc.Subscriber) {
	game, err := b.library.Get(params.StringOpt(req.Params, "id", ""))
	if err == nil {
		err = b.prefixDeletable(game, params.BoolOpt(req.Params, "backUp", true))
	}
	if err == nil {
		err = removePrefix(game.Prefix)
	}
	b.publishGames()
	respond(w, req, nil, err)
}

// removePrefix deletes a prefix whole, so the next start makes it again. Folders a game or installer made read-only
// are made writable first; what was left of the prefix would be taken for a new one.
func removePrefix(dir string) error {
	if os.RemoveAll(dir) == nil {
		return nil
	}
	_ = filepath.WalkDir(dir, func(path string, entry fs.DirEntry, err error) error {
		if err != nil || !entry.IsDir() {
			return nil
		}
		if info, err := entry.Info(); err == nil {
			_ = os.Chmod(path, info.Mode().Perm()|0o700)
		}
		return nil
	})
	if err := os.RemoveAll(dir); err != nil {
		return fmt.Errorf("the prefix is only partly deleted: %w", err)
	}
	return nil
}

// prefixDeletable checks that a game's prefix is one, and that no game using it runs, and backs up the saves in it
// when asked. Failing to back them up keeps the prefix.
func (b *Backend) prefixDeletable(game library.Game, backUp bool) error {
	if game.Prefix == "" || !compat.IsPrefix(game.Prefix) {
		return errors.New("there is no Windows prefix to delete")
	}
	running := b.runner.Running()
	for _, g := range append(b.library.SharingPrefix(game.ID), game) {
		if _, is := running[g.ID]; is {
			return fmt.Errorf("%s is running in this prefix", g.Name)
		}
		if _, is := running[toolKey(g.ID)]; is {
			return errToolRunning
		}
	}
	if !backUp {
		return nil
	}
	return b.backUpBeforeRemoving(game)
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
	settingUp, err := b.launch(game.ID, overlayEnv(req.Params))
	if pid := params.IntOpt(req.Params, "stopWith", 0); err == nil && pid > 1 {
		go b.stopWith(game.ID, pid)
	}
	if errors.Is(err, runner.ErrNotExecutable) {
		respond(w, req, map[string]any{"needsExecutable": true}, nil)
		return
	}
	respond(w, req, map[string]any{"settingUp": settingUp, "pid": b.runner.PID(game.ID), "missing32": err == nil && missing32(game)}, err)
}

// missing32 is true for a 32-bit game on a system without the drivers it draws with. Scripts are not looked into.
func missing32(game library.Game) bool {
	if game.Launcher != "" {
		return false
	}
	is32 := compat.Is32Bit(game.Exec)
	if game.Platform == library.Windows {
		is32 = compat.Is32BitWindows(game.Exec)
	}
	return is32 && !compat.CheckGraphics().OpenGL32
}

// launch also tells whether a new prefix has to be filled first, during which there is nothing to see.
func (b *Backend) launch(id string, extra map[string]string) (settingUp bool, err error) {
	game, err := b.library.Get(id)
	if err != nil {
		return false, err
	}
	addEnv(&game, extra)
	if _, is := b.runner.Running()[toolKey(id)]; is {
		return false, errToolRunning
	}
	if game.Launcher != "" {
		start, err := launchers.Through(game.Launcher)
		if err != nil {
			return false, fmt.Errorf("cannot start %s: %w", game.Name, err)
		}
		return false, b.started(id, b.runner.RunThrough(game, start.Command, start.Process))
	}
	var through compat.Launch
	switch {
	case game.Platform == library.Windows:
		b.compat.UseFixes(&game)
		through, err = b.compat.Prepare(b.ctx, game)
	case game.SteamRuntime:
		through, err = b.compat.InRuntime(b.ctx, game)
	default:
		through.Env = game.Env
	}
	if err != nil {
		return false, err
	}
	command := through.Command
	game.Env, settingUp = through.Env, through.New
	wrap, err := runner.Wrap(game)
	if err != nil {
		return false, err
	}
	// Behind another command, the runner cannot tell that the game itself is not allowed to start.
	if (len(command) > 0 && game.SteamRuntime || len(command) == 0 && len(wrap) > 0) && !isExecutable(game.Exec) {
		return false, runner.ErrNotExecutable
	}
	return settingUp, b.started(id, b.runner.Launch(game, append(wrap, command...)...))
}

func (b *Backend) started(id string, err error) error {
	if err != nil {
		return err
	}
	select {
	case b.playing <- struct{}{}:
	default:
	}
	go b.keepAwake()
	_ = b.library.Update(id, func(g *library.Game) { g.LastPlayed = time.Now().Unix() })
	b.publishGames()
	return nil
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
	game := library.Game{
		Name:   params.StringOpt(req.Params, "name", ""),
		Exec:   params.StringOpt(req.Params, "exec", ""),
		Runner: params.StringOpt(req.Params, "runner", ""),
	}
	fixes, proton := b.compat.Fixes(game)
	w.Respond(req.ID, map[string]any{"fixes": fixes, "proton": proton, "dxvk": b.compat.UsesDXVK(game), "vulkan": b.compat.HasVulkan()})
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
// handleDropped tells what a file dropped on the window is: a folder of games, an installer or a game.
func (b *Backend) handleDropped(_ context.Context, w *ipc.ConnWriter, req ipc.Request, _ *ipc.Subscriber) {
	path := params.StringOpt(req.Params, "path", "")
	info, err := os.Stat(path)
	if err != nil {
		respond(w, req, nil, err)
		return
	}
	kind := "game"
	switch {
	case info.IsDir():
		kind = "folder"
	case install.Installer(path):
		kind = "installer"
	}
	platform := ""
	switch strings.ToLower(filepath.Ext(path)) {
	case ".exe", ".msi", ".bat":
		platform = library.Windows
	}
	respond(w, req, map[string]any{"kind": kind, "platform": platform}, nil)
}

func (b *Backend) handleDialog(ctx context.Context, w *ipc.ConnWriter, req ipc.Request, _ *ipc.Subscriber) {
	conn, err := dbus.ConnectSessionBus()
	if err != nil {
		respond(w, req, nil, err)
		return
	}
	defer conn.Close()
	title, dir := params.StringOpt(req.Params, "title", ""), params.StringOpt(req.Params, "dir", "")
	var picked string
	if name := params.StringOpt(req.Params, "saveAs", ""); name != "" {
		picked, err = portal.SaveFile(ctx, conn, portal.SaveFileOptions{Title: title, Dir: dir, Name: name})
	} else {
		picked, err = pickPath(ctx, conn, title, dir, params.BoolOpt(req.Params, "folder", false))
	}
	switch {
	case errors.Is(err, portal.ErrCancelled):
		respond(w, req, map[string]any{"path": ""}, nil)
	case errors.Is(err, portal.ErrNoPortal):
		respond(w, req, nil, errors.New("no file chooser is available, type the path instead"))
	default:
		respond(w, req, map[string]any{"path": picked}, err)
	}
}
