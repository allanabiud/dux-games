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

// changeSteam only closes an open Steam after the user agreed to it.
func (b *Backend) changeSteam(w *ipc.ConnWriter, req ipc.Request, change func() error) {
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
