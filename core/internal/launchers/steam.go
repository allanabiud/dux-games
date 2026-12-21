package launchers

import (
	"errors"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/allanabiud/dux-games/core/internal/library"
)

const (
	steamFlatpak = "com.valvesoftware.Steam"
	// Steam puts these files next to its games. Everything else it installs for them is marked as a tool.
	steamRedistributables = "228980"
	steamInstalled        = 4
)

var steamID = regexp.MustCompile(`^[0-9]+$`)

// steam is one installation: the system's or the one from Flathub.
type steam struct {
	root    string
	command []string
}

type steamApp struct {
	id, name string
	windows  bool
}

func steamInstalls() []steam {
	flatpak := []string{"flatpak", "run", steamFlatpak}
	found := []steam{}
	for _, s := range []steam{
		{filepath.Join(dataHome(), "Steam"), []string{"steam"}},
		{filepath.Join(homeDir(), ".steam/steam"), []string{"steam"}},
		{filepath.Join(homeDir(), ".var/app", steamFlatpak, ".local/share/Steam"), flatpak},
		{filepath.Join(homeDir(), ".var/app", steamFlatpak, "data/Steam"), flatpak},
	} {
		root, err := filepath.EvalSymlinks(s.root)
		if err != nil || !isDir(filepath.Join(root, "steamapps")) || slices.ContainsFunc(found, func(other steam) bool { return other.root == root }) {
			continue
		}
		s.root = root
		found = append(found, s)
	}
	return found
}

func steamSources() []Source {
	sources := []Source{}
	for _, s := range steamInstalls() {
		source := Source{Kind: Steam, Path: s.root}
		apps, err := s.apps()
		source.Err = err
		played := s.played()
		for _, app := range apps {
			game := played[app.id]
			game.Name, game.Launcher = app.name, Steam+":"+app.id
			if app.windows {
				game.Platform = library.Windows
			}
			game.Art = s.artwork(app.id)
			game.Icon = game.Art["grid"]
			source.Games = append(source.Games, game)
		}
		sources = append(sources, source)
	}
	return sources
}

// libraries are the folders Steam installs to, which can be on several drives.
func (s steam) libraries() ([]string, error) {
	all := []string{filepath.Join(s.root, "steamapps")}
	list := filepath.Join(all[0], "libraryfolders.vdf")
	if !isFile(list) {
		return all, nil
	}
	file, err := readVDF(list)
	if err != nil {
		return all, err
	}
	folders := file.block("libraryfolders")
	for key := range folders {
		if !steamID.MatchString(key) {
			continue
		}
		// Older versions have the path alone.
		path := folders.text(key)
		if path == "" {
			path = folders.block(key).text("path")
		}
		if path, err := filepath.EvalSymlinks(filepath.Join(path, "steamapps")); err == nil && !slices.Contains(all, path) {
			all = append(all, path)
		}
	}
	return all, nil
}

func (s steam) apps() ([]steamApp, error) {
	libraries, err := s.libraries()
	apps := map[string]steamApp{}
	for _, dir := range libraries {
		manifests, _ := filepath.Glob(filepath.Join(dir, "appmanifest_*.acf"))
		for _, path := range manifests {
			if app, ok := readSteamApp(dir, path); ok {
				apps[app.id] = app
			}
		}
	}
	sorted := make([]steamApp, 0, len(apps))
	for _, app := range apps {
		sorted = append(sorted, app)
	}
	slices.SortFunc(sorted, func(a, b steamApp) int {
		return strings.Compare(strings.ToLower(a.name)+a.id, strings.ToLower(b.name)+b.id)
	})
	return sorted, err
}

// readSteamApp is false for what is no game or not fully installed.
func readSteamApp(dir, path string) (steamApp, bool) {
	file, err := readVDF(path)
	if err != nil {
		return steamApp{}, false
	}
	state := file.block("AppState")
	app := steamApp{id: state.text("appid"), name: strings.TrimSpace(state.text("name"))}
	flags, _ := strconv.Atoi(state.text("StateFlags"))
	files := filepath.Join(dir, "common", state.text("installdir"))
	switch {
	case !steamID.MatchString(app.id), app.name == "", app.id == steamRedistributables:
		return app, false
	case flags&steamInstalled == 0, !isDir(files), isFile(filepath.Join(files, "toolmanifest.vdf")):
		return app, false
	}
	app.windows = state.block("UserConfig").text("platform_override_source") == library.Windows
	return app, true
}

// played has the playtime of every game. With several accounts the one that played it the most counts.
func (s steam) played() map[string]library.Game {
	played := map[string]library.Game{}
	configs, _ := filepath.Glob(filepath.Join(s.root, "userdata/*/config/localconfig.vdf"))
	for _, path := range configs {
		file, err := readVDF(path)
		if err != nil {
			continue
		}
		apps := file.block("UserLocalConfigStore", "Software", "Valve", "Steam", "apps")
		for id := range apps {
			minutes, _ := strconv.ParseInt(apps.block(id).text("Playtime"), 10, 64)
			last, _ := strconv.ParseInt(apps.block(id).text("LastPlayed"), 10, 64)
			played[id] = library.Game{Playtime: max(played[id].Playtime, minutes*60), LastPlayed: max(played[id].LastPlayed, last)}
		}
	}
	return played
}

// artwork is what Steam downloaded for its own library. Newer files are in a folder named after their content.
func (s steam) artwork(id string) map[string]string {
	cache := filepath.Join(s.root, "appcache/librarycache")
	art := map[string]string{}
	for kind, names := range map[string][]string{
		"grid": {"library_600x900.jpg", "library_capsule.jpg"},
		"hero": {"library_hero.jpg"},
		"logo": {"logo.png"},
	} {
		for _, name := range names {
			for _, pattern := range []string{filepath.Join(cache, id, name), filepath.Join(cache, id, "*", name), filepath.Join(cache, id+"_"+name)} {
				if found, _ := filepath.Glob(pattern); art[kind] == "" && len(found) > 0 {
					art[kind] = found[0]
				}
			}
		}
	}
	return art
}

func startSteam(id string) (Start, error) {
	missing := errors.New("install Steam, it starts this game")
	for _, s := range steamInstalls() {
		apps, err := s.apps()
		if err != nil {
			return Start{}, err
		}
		if !slices.ContainsFunc(apps, func(app steamApp) bool { return app.id == id }) {
			missing = errGone
			continue
		}
		if _, err := exec.LookPath(s.command[0]); err != nil {
			continue
		}
		return Start{
			Command: append(s.command[:len(s.command):len(s.command)], "steam://rungameid/"+id),
			Process: `SteamLaunch AppId=` + id + `( |$)`,
		}, nil
	}
	return Start{}, missing
}
