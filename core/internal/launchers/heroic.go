package launchers

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/allanabiud/dux-games/core/internal/install"
	"github.com/allanabiud/dux-games/core/internal/library"
)

const (
	heroicFlatpak = "com.heroicgameslauncher.hgl"
	// Its stores, as Heroic names them.
	heroicGOG    = "gog"
	heroicEpic   = "legendary"
	heroicAmazon = "nile"
	heroicOwn    = "sideload"
	maxHeroic    = 64 << 20
)

type heroic struct {
	config  string
	command []string
}

// heroicGame is what Heroic knows about an installed game, in any of its stores.
type heroicGame struct {
	store, id, name, platform, dir, exe string
}

func heroicInstalls() []heroic {
	found := []heroic{}
	for _, h := range []heroic{
		{filepath.Join(configHome(), "heroic"), []string{"heroic"}},
		{filepath.Join(homeDir(), ".var/app", heroicFlatpak, "config/heroic"), []string{"flatpak", "run", heroicFlatpak}},
	} {
		if isDir(h.config) {
			found = append(found, h)
		}
	}
	return found
}

func heroicSources() []Source {
	sources := []Source{}
	for _, h := range heroicInstalls() {
		source := Source{Kind: Heroic, Path: h.config}
		played := h.played()
		for _, from := range h.installed() {
			game, ok := h.convert(from)
			if !ok {
				continue
			}
			game.Playtime, game.LastPlayed = played[from.id].Playtime, played[from.id].LastPlayed
			source.Games = append(source.Games, game)
		}
		sources = append(sources, source)
	}
	return sources
}

// readHeroic leaves value as it is when the file is missing or unreadable.
func readHeroic(path string, value any) bool {
	info, err := os.Stat(path)
	if err != nil || info.Size() > maxHeroic {
		return false
	}
	data, err := os.ReadFile(path)
	return err == nil && json.Unmarshal(data, value) == nil
}

func (h heroic) installed() []heroicGame {
	var games []heroicGame
	add := func(game heroicGame) {
		game.dir = expandHome(game.dir)
		if game.id != "" && game.name != "" && filepath.IsAbs(game.dir) && isDir(game.dir) {
			games = append(games, game)
		}
	}

	var gog struct {
		Installed []struct {
			ID       string `json:"appName"`
			Platform string `json:"platform"`
			Dir      string `json:"install_path"`
			Exe      string `json:"executable"`
			DLC      bool   `json:"is_dlc"`
		} `json:"installed"`
	}
	readHeroic(filepath.Join(h.config, "gog_store/installed.json"), &gog)
	titles := h.titles("store_cache/gog_library.json")
	for _, g := range gog.Installed {
		if !g.DLC {
			add(heroicGame{store: heroicGOG, id: g.ID, name: titles[g.ID].Title, platform: g.Platform, dir: g.Dir, exe: g.Exe})
		}
	}

	var epic map[string]struct {
		Title    string `json:"title"`
		Platform string `json:"platform"`
		Dir      string `json:"install_path"`
		Exe      string `json:"executable"`
		DLC      bool   `json:"is_dlc"`
	}
	readHeroic(filepath.Join(h.config, "legendaryConfig/legendary/installed.json"), &epic)
	for id, g := range epic {
		if !g.DLC {
			add(heroicGame{store: heroicEpic, id: id, name: g.Title, platform: g.Platform, dir: g.Dir, exe: g.Exe})
		}
	}

	var amazon []struct {
		ID  string `json:"id"`
		Dir string `json:"path"`
	}
	readHeroic(filepath.Join(h.config, "nile_config/nile/installed.json"), &amazon)
	var products []struct {
		Product struct {
			ID    string `json:"id"`
			Title string `json:"title"`
		} `json:"product"`
	}
	readHeroic(filepath.Join(h.config, "nile_config/nile/library.json"), &products)
	for _, g := range amazon {
		at := slices.IndexFunc(products, func(p struct {
			Product struct {
				ID    string `json:"id"`
				Title string `json:"title"`
			} `json:"product"`
		}) bool {
			return p.Product.ID == g.ID
		})
		if at >= 0 {
			add(heroicGame{store: heroicAmazon, id: g.ID, name: products[at].Product.Title, platform: library.Windows, dir: g.Dir})
		}
	}

	for id, g := range h.titles("sideload_apps/library.json") {
		if g.Installed == nil || *g.Installed {
			exe := expandHome(g.Install.Exe)
			add(heroicGame{store: heroicOwn, id: id, name: g.Title, platform: g.Install.Platform, dir: filepath.Dir(exe), exe: exe})
		}
	}

	slices.SortFunc(games, func(a, b heroicGame) int {
		return strings.Compare(strings.ToLower(a.name)+a.id, strings.ToLower(b.name)+b.id)
	})
	return games
}

// heroicListed is a game of a store's library, with its artwork's addresses.
type heroicListed struct {
	ID         string `json:"app_name"`
	Title      string `json:"title"`
	Installed  *bool  `json:"is_installed"`
	Cover      string `json:"art_square"`
	Wide       string `json:"art_cover"`
	Background string `json:"art_background"`
	Logo       string `json:"art_logo"`
	Install    struct {
		Exe      string `json:"executable"`
		Platform string `json:"platform"`
	} `json:"install"`
}

func (h heroic) titles(file string) map[string]heroicListed {
	var list struct {
		Games []heroicListed `json:"games"`
	}
	readHeroic(filepath.Join(h.config, file), &list)
	byID := map[string]heroicListed{}
	for _, g := range list.Games {
		g.Title = strings.TrimSpace(g.Title)
		if g.ID != "" {
			byID[g.ID] = g
		}
	}
	return byID
}

// convert starts GOG's games and the ones added by hand from here, with Heroic's settings. Heroic starts the rest.
func (h heroic) convert(from heroicGame) (library.Game, bool) {
	game := library.Game{Name: from.name, Art: h.artwork(from)}
	game.Icon = game.Art["icon"]
	windows := strings.EqualFold(from.platform, library.Windows)
	if !windows && !strings.EqualFold(from.platform, "linux") {
		return game, false
	}
	if windows {
		game.Platform = library.Windows
	}
	if from.store != heroicGOG && from.store != heroicOwn {
		game.Launcher = Heroic + ":" + from.store + ":" + from.id
		return game, true
	}
	exe, args, dir := h.program(from, windows)
	if exe == "" {
		game.Launcher = Heroic + ":" + from.store + ":" + from.id
		return game, true
	}
	game.Exec, game.Args, game.Dir = exe, args, dir
	h.settings(&game, from.id, windows)
	return game, true
}

// program is what starts a game: the one Heroic was told, GOG's main task, or GOG's start script on Linux.
func (h heroic) program(from heroicGame, windows bool) (exe, args, dir string) {
	if from.exe != "" {
		exe = from.exe
		if !filepath.IsAbs(exe) {
			exe = filepath.Join(from.dir, strings.ReplaceAll(exe, `\`, "/"))
		}
		if isFile(exe) {
			return exe, "", filepath.Dir(exe)
		}
		return "", "", ""
	}
	if !windows {
		if start := filepath.Join(from.dir, "start.sh"); isFile(start) {
			return start, "", from.dir
		}
		return "", "", ""
	}
	tasks := install.GOGTasks(from.dir)
	if len(tasks) == 0 {
		return "", "", ""
	}
	return tasks[0].Exec, tasks[0].Args, tasks[0].Dir
}

// settings takes over what Heroic was set to start the game with. A missing prefix is made anew here.
func (h heroic) settings(game *library.Game, id string, windows bool) {
	var file map[string]json.RawMessage
	readHeroic(filepath.Join(h.config, "GamesConfig", id+".json"), &file)
	var settings struct {
		Prefix  string `json:"winePrefix"`
		Version struct {
			Name string `json:"name"`
			Type string `json:"type"`
		} `json:"wineVersion"`
		Env []struct {
			Key   string `json:"key"`
			Value string `json:"value"`
		} `json:"enviromentOptions"`
		GameMode bool `json:"useGameMode"`
		ShowFPS  bool `json:"showFps"`
	}
	if json.Unmarshal(file[id], &settings) != nil {
		return
	}
	for _, env := range settings.Env {
		if env.Key == "" {
			continue
		}
		if game.Env == nil {
			game.Env = map[string]string{}
		}
		game.Env[env.Key] = env.Value
	}
	if settings.GameMode {
		game.Tools = append(game.Tools, library.GameMode)
	}
	if settings.ShowFPS {
		game.Tools = append(game.Tools, library.MangoHud)
	}
	if prefix := expandHome(settings.Prefix); windows && filepath.IsAbs(prefix) && isDir(prefix) {
		game.Prefix = prefix
		game.Runner = settings.Version.Name
	}
}

// artwork is what Heroic downloaded, named after the address it came from.
func (h heroic) artwork(from heroicGame) map[string]string {
	listed := map[string]heroicListed{}
	switch from.store {
	case heroicGOG:
		listed = h.titles("store_cache/gog_library.json")
	case heroicEpic:
		listed = h.titles("store_cache/legendary_library.json")
	case heroicAmazon:
		listed = h.titles("store_cache/nile_library.json")
	case heroicOwn:
		listed = h.titles("sideload_apps/library.json")
	}
	g := listed[from.id]
	art := map[string]string{}
	cached := func(kind string, addresses ...string) {
		for _, address := range addresses {
			path := h.cached(address)
			if art[kind] == "" && path != "" {
				art[kind] = path
			}
		}
	}
	cached("grid", g.Cover)
	cached("hero", g.Background, g.Wide)
	cached("logo", g.Logo)
	if icon := filepath.Join(h.config, "icons", from.id+".png"); isFile(icon) {
		art["icon"] = icon
	}
	return art
}

// cached also takes a file of the user's own, which games added by hand can have.
func (h heroic) cached(address string) string {
	if path := expandHome(address); filepath.IsAbs(path) && isFile(path) {
		return path
	}
	if parsed, err := url.Parse(address); err != nil || parsed.Scheme != "https" && parsed.Scheme != "http" {
		return ""
	}
	sum := sha256.Sum256([]byte(address))
	path := filepath.Join(h.config, "images-cache", hex.EncodeToString(sum[:]))
	if !isFile(path) {
		return ""
	}
	return path
}

// played is in minutes, with the dates as text.
func (h heroic) played() map[string]library.Game {
	var times map[string]struct {
		Last  string  `json:"lastPlayed"`
		Total float64 `json:"totalPlayed"`
	}
	readHeroic(filepath.Join(h.config, "store/timestamp.json"), &times)
	played := map[string]library.Game{}
	for id, t := range times {
		game := library.Game{Playtime: int64(t.Total * 60)}
		if last, err := time.Parse(time.RFC3339, t.Last); err == nil {
			game.LastPlayed = last.Unix()
		}
		played[id] = game
	}
	return played
}

var heroicStore = regexp.MustCompile(`^(legendary|gog|nile|sideload):[^\s/:]+`)

// startHeroic asks Heroic for the game without its window. The game is found by its folder, which is in the command
// line of what Heroic starts.
func startHeroic(id string) (Start, error) {
	store, appName, _ := strings.Cut(id, ":")
	if !heroicStore.MatchString(id) {
		return Start{}, errGone
	}
	for _, h := range heroicInstalls() {
		installed := h.installed()
		at := slices.IndexFunc(installed, func(g heroicGame) bool { return g.store == store && g.id == appName })
		if at < 0 {
			continue
		}
		if _, err := exec.LookPath(h.command[0]); err != nil {
			return Start{}, errors.New("install Heroic, it starts this game")
		}
		launch := url.URL{Scheme: "heroic", Host: "launch", RawQuery: url.Values{"appName": {appName}, "runner": {store}, "gui": {"false"}}.Encode()}
		return Start{
			Command: append(slices.Clone(h.command), launch.String()),
			Process: regexp.QuoteMeta(strings.TrimSuffix(installed[at].dir, "/") + "/"),
		}, nil
	}
	return Start{}, errGone
}
