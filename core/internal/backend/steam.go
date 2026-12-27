package backend

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"

	"github.com/allanabiud/dux-games/core/internal/launchers"
	"github.com/allanabiud/dux-games/core/internal/library"
	"github.com/duxlabs-dev/dux-go/ipc"
	"github.com/duxlabs-dev/dux-go/ipc/params"
	"github.com/duxlabs-dev/dux-go/log"
	"golang.org/x/sys/unix"
)

const preload = "LD_PRELOAD"

// SteamEnv is what a game needs from Steam's surroundings for the overlay and Steam Input. The rest of them are
// meant for programs that Steam starts itself, such as its own libraries.
var SteamEnv = []string{
	preload, "SteamAppId", "SteamGameId", "SteamOverlayGameId", "SteamClientLaunch", "SteamEnv", "EnableConfiguratorSupport",
	"ENABLE_VK_LAYER_VALVE_steam_overlay_1", "SDL_GAMECONTROLLER_ALLOW_STEAM_VIRTUAL_GAMEPAD", "SDL_GAMECONTROLLER_IGNORE_DEVICES",
}

func overlayEnv(from map[string]any) map[string]string {
	env := map[string]string{}
	if err := decode(from, "env", &env); err != nil {
		return nil
	}
	for name := range env {
		if !slices.Contains(SteamEnv, name) {
			delete(env, name)
		}
	}
	return env
}

// addEnv leaves what the user set for the game as it is.
func addEnv(game *library.Game, extra map[string]string) {
	for name, value := range extra {
		if game.Env == nil {
			game.Env = map[string]string{}
		}
		own, set := game.Env[name]
		switch {
		case !set:
			game.Env[name] = value
		case name == preload && own != "":
			game.Env[name] = own + ":" + value
		}
	}
}

func (b *Backend) handleSteamAdd(_ context.Context, w *ipc.ConnWriter, req ipc.Request, _ *ipc.Subscriber) {
	game, err := b.library.Get(params.StringOpt(req.Params, "id", ""))
	if err == nil && strings.HasPrefix(game.Launcher, launchers.Steam+":") {
		err = errors.New("this game is in Steam already")
	}
	if err != nil {
		respond(w, req, nil, err)
		return
	}
	b.changeSteam(w, req, func() error { return launchers.AddToSteam(game, ownProgram()) })
}

func (b *Backend) handleSteamRemove(_ context.Context, w *ipc.ConnWriter, req ipc.Request, _ *ipc.Subscriber) {
	b.changeSteam(w, req, func() error { return launchers.RemoveFromSteam(params.StringOpt(req.Params, "id", "")) })
}

// updateSteam brings the games in Steam up to date while it is closed. It runs when the app starts, its window opens or
// a game ended, which is when Steam may have been closed since.
func (b *Backend) updateSteam() {
	if !b.steamList.TryLock() {
		return
	}
	defer b.steamList.Unlock()
	inSteam := launchers.InSteam()
	if len(inSteam) == 0 || launchers.SteamOpen() {
		return
	}
	updated, program := false, ownProgram()
	for _, game := range b.library.List() {
		entry, listed := inSteam[game.ID]
		if !listed || !entry.Outdated(game, program) {
			continue
		}
		if err := launchers.AddToSteam(game, program); err != nil {
			log.Warnf("updating %s in Steam: %v", game.Name, err)
			continue
		}
		updated = true
	}
	if updated {
		b.publishGames()
	}
}

// stopWith stops the game when the process that asked for it ends first. Steam kills what it started when its Stop
// button is held, and the game would stay.
func (b *Backend) stopWith(id string, pid int) {
	fd, err := unix.PidfdOpen(pid, 0)
	if err != nil {
		return
	}
	defer unix.Close(fd)
	for {
		_, err := unix.Poll([]unix.PollFd{{Fd: int32(fd), Events: unix.POLLIN}}, -1)
		if !errors.Is(err, unix.EINTR) {
			break
		}
	}
	if err := b.runner.Stop(id, false); err == nil {
		log.Infof("stopping %s, which was started by a process that is gone", id)
	}
}

// changeSteam only closes an open Steam after the user agreed to it.
func (b *Backend) changeSteam(w *ipc.ConnWriter, req ipc.Request, change func() error) {
	b.steamList.Lock()
	defer b.steamList.Unlock()
	err := change()
	if errors.Is(err, launchers.ErrSteamOpen) {
		if !params.BoolOpt(req.Params, "closeSteam", false) {
			respond(w, req, map[string]any{"steamOpen": true}, nil)
			return
		}
		err = launchers.WithSteamClosed(change)
	}
	b.publishGames()
	respond(w, req, nil, err)
}

// ownProgram is where updates put the app too. The path of the running one goes away with its file.
func ownProgram() string {
	if path, err := exec.LookPath("dgames"); err == nil && filepath.IsAbs(path) {
		return path
	}
	path, _ := os.Executable()
	return strings.TrimSuffix(path, " (deleted)")
}
