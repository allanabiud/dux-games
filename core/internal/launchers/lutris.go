package launchers

import (
	"database/sql"
	"errors"
	"fmt"
	"maps"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/allanabiud/dux-games/core/internal/library"
	"go.yaml.in/yaml/v3"
	_ "modernc.org/sqlite" // reads Lutris' database
)

const lutrisFlatpak = "net.lutris.Lutris"

// lutris is one installation: the system's or the one from Flathub.
type lutris struct {
	data    string
	config  string
	command []string
}

type lutrisGame struct {
	id, name, slug, runner, dir, config string
	hours                               float64
	lastPlayed                          int64
}

func lutrisInstalls() []lutris {
	flatpak := filepath.Join(homeDir(), ".var/app", lutrisFlatpak)
	found := []lutris{}
	for _, l := range []lutris{
		{filepath.Join(dataHome(), "lutris"), filepath.Join(configHome(), "lutris"), []string{"lutris"}},
		{filepath.Join(flatpak, "data/lutris"), filepath.Join(flatpak, "config/lutris"), []string{"flatpak", "run", lutrisFlatpak}},
	} {
		if !isFile(l.database()) {
			continue
		}
		// Newer versions keep their settings with the data, unless the old folder is there.
		if !isDir(l.config) {
			l.config = l.data
		}
		found = append(found, l)
	}
	return found
}

func (l lutris) database() string { return filepath.Join(l.data, "pga.db") }

func lutrisSources() []Source {
	sources := []Source{}
	for _, l := range lutrisInstalls() {
		source := Source{Kind: Lutris, Path: l.data}
		games, err := l.games("installed = 1")
		source.Err = err
		for _, game := range games {
			// Those come from Steam itself.
			if game.runner == "steam" {
				continue
			}
			if converted, ok := l.convert(game); ok {
				source.Games = append(source.Games, converted)
			}
		}
		sources = append(sources, source)
	}
	return sources
}

func (l lutris) games(where string, args ...any) ([]lutrisGame, error) {
	address := url.URL{Scheme: "file", Path: l.database(), RawQuery: "mode=ro&_pragma=busy_timeout(2000)"}
	db, err := sql.Open("sqlite", address.String())
	if err != nil {
		return nil, err
	}
	defer db.Close()
	rows, err := db.Query(`SELECT id, COALESCE(name, ''), COALESCE(slug, ''), COALESCE(runner, ''), COALESCE(directory, ''), COALESCE(configpath, ''),
		CAST(COALESCE(playtime, 0) AS REAL), CAST(COALESCE(lastplayed, 0) AS INTEGER) FROM games WHERE `+where+` ORDER BY name COLLATE NOCASE`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var games []lutrisGame
	for rows.Next() {
		var g lutrisGame
		if err := rows.Scan(&g.id, &g.name, &g.slug, &g.runner, &g.dir, &g.config, &g.hours, &g.lastPlayed); err != nil {
			return nil, err
		}
		games = append(games, g)
	}
	return games, rows.Err()
}

// convert is false for a game whose files are gone.
func (l lutris) convert(from lutrisGame) (library.Game, bool) {
	game := library.Game{Name: from.name, Playtime: int64(from.hours * 3600), LastPlayed: from.lastPlayed, Icon: l.icon(from.slug)}
	settings := l.settings(from)
	exe := text(settings["game"], "exe")
	if exe != "" {
		exe = expandHome(exe)
		if !filepath.IsAbs(exe) {
			exe = filepath.Join(expandHome(from.dir), exe)
		}
		if !isFile(exe) {
			return game, false
		}
	}
	direct := false
	switch from.runner {
	case "linux":
		direct = filepath.IsAbs(exe)
	case "wine":
		direct = filepath.IsAbs(exe) && setUpWine(&game, exe, settings)
	}
	if !direct {
		game.Launcher = Lutris + ":" + from.id
		return game, from.name != ""
	}
	game.Exec = exe
	game.Args = text(settings["game"], "args")
	game.Dir = filepath.Dir(exe)
	if dir := expandHome(text(settings["game"], "working_dir")); filepath.IsAbs(dir) {
		game.Dir = dir
	}
	addSystem(&game, settings)
	return game, true
}

func (l lutris) icon(slug string) string {
	for _, path := range []string{
		filepath.Join(filepath.Dir(l.data), "icons/hicolor/128x128/apps/lutris_"+slug+".png"),
		filepath.Join(l.data, "coverart", slug+".jpg"),
		filepath.Join(l.data, "coverart", slug+".png"),
	} {
		if slug != "" && isFile(path) {
			return path
		}
	}
	return ""
}

// settings puts what is set for the game over what is set for its runner and for everything.
func (l lutris) settings(game lutrisGame) map[string]map[string]any {
	merged := map[string]map[string]any{"game": {}, "system": {}, game.runner: {}}
	env := map[string]any{}
	for _, path := range []string{"system.yml", "runners/" + game.runner + ".yml", "games/" + game.config + ".yml"} {
		data, err := os.ReadFile(filepath.Join(l.config, path))
		if err != nil {
			continue
		}
		var parts map[string]any
		if yaml.Unmarshal(data, &parts) != nil {
			continue
		}
		for name, into := range merged {
			part, _ := parts[name].(map[string]any)
			maps.Copy(into, part)
			if name == "system" {
				own, _ := part["env"].(map[string]any)
				maps.Copy(env, own)
			}
		}
	}
	merged["system"]["env"] = env
	return merged
}

func text(from map[string]any, key string) string {
	if from[key] == nil {
		return ""
	}
	return strings.TrimSpace(fmt.Sprint(from[key]))
}

// setUpWine is false when the game needs Lutris: it starts with something other than a program, or has no prefix.
func setUpWine(game *library.Game, exe string, settings map[string]map[string]any) bool {
	prefix := expandHome(text(settings["game"], "prefix"))
	for dir := filepath.Dir(exe); prefix == "" && dir != "/"; dir = filepath.Dir(dir) {
		if isDir(filepath.Join(dir, "drive_c")) {
			prefix = dir
		}
	}
	if !library.IsWindowsProgram(exe) || !filepath.IsAbs(prefix) {
		return false
	}
	game.Platform, game.Prefix = library.Windows, prefix
	game.Runner = text(settings["wine"], "version")
	// Proton has no 32-bit prefixes.
	if text(settings["game"], "arch") == "win32" {
		game.Runner = "wine"
	}
	overrides, _ := settings["wine"]["overrides"].(map[string]any)
	for name := range overrides {
		order, known := dllOrder(text(overrides, name))
		if !known || !library.IsDLLName(name) {
			continue
		}
		if game.Dlls == nil {
			game.Dlls = map[string]string{}
		}
		game.Dlls[name] = order
	}
	return true
}

func dllOrder(value string) (order string, known bool) {
	value = strings.NewReplacer("native", "n", "builtin", "b", " ", "").Replace(strings.ToLower(value))
	switch value {
	case "n", "b", "n,b", "b,n":
		return value, true
	case "", "d", "disabled":
		return "", true
	}
	return "", false
}

func addSystem(game *library.Game, settings map[string]map[string]any) {
	system := settings["system"]
	env, _ := system["env"].(map[string]any)
	for key := range env {
		if game.Env == nil {
			game.Env = map[string]string{}
		}
		game.Env[key] = text(env, key)
	}
	game.Wrapper = text(system, "prefix_command")
	for _, tool := range []string{library.GameMode, library.MangoHud, library.Gamescope} {
		if on, _ := system[tool].(bool); on {
			game.Tools = append(game.Tools, tool)
		}
	}
	if on, _ := system[library.Gamescope].(bool); on {
		game.Gamescope = gamescopeOptions(system)
	}
}

func gamescopeOptions(system map[string]any) string {
	options := []string{}
	for _, size := range [][3]string{{"gamescope_output_res", "-W", "-H"}, {"gamescope_game_res", "-w", "-h"}} {
		if width, height, ok := strings.Cut(text(system, size[0]), "x"); ok {
			options = append(options, size[1], width, size[2], height)
		}
	}
	if limit := text(system, "gamescope_fps_limiter"); limit != "" {
		options = append(options, "-r", limit)
	}
	for _, key := range []string{"gamescope_window_mode", "gamescope_flags"} {
		if value := text(system, key); value != "" {
			options = append(options, value)
		}
	}
	return strings.Join(options, " ")
}

func startLutris(id string) (Start, error) {
	missing := errors.New("install Lutris, it starts this game")
	for _, l := range lutrisInstalls() {
		games, err := l.games("id = ? AND installed = 1", id)
		if err != nil {
			return Start{}, err
		}
		if len(games) == 0 {
			missing = errGone
			continue
		}
		if _, err := exec.LookPath(l.command[0]); err != nil {
			continue
		}
		return Start{
			Command: append(l.command[:len(l.command):len(l.command)], "lutris:rungameid/"+id),
			Process: `lutris-wrapper:? ` + regexp.QuoteMeta(games[0].name),
		}, nil
	}
	return Start{}, missing
}
