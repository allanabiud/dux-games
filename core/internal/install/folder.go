package install

import (
	"cmp"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/allanabiud/dux-games/core/internal/library"
	"github.com/allanabiud/dux-games/core/internal/scan"
)

// WindowsGames finds the games in a folder that have no Linux version, which linux holds, next to them.
func WindowsGames(dir string, linux []scan.Found) []scan.Found {
	if len(linux) == 0 && isGameFolder(dir) {
		if game, ok := windowsGame(dir); ok {
			return []scan.Found{game}
		}
	}
	taken := map[string]bool{}
	for _, game := range linux {
		taken[game.Dir] = !strings.EqualFold(filepath.Ext(game.Exec), ".appimage") || game.Dir != dir
	}
	if taken[dir] {
		return nil
	}
	var found []scan.Found
	entries, _ := os.ReadDir(dir)
	for _, entry := range entries {
		sub := filepath.Join(dir, entry.Name())
		if info, err := os.Stat(sub); err != nil || !info.IsDir() || taken[sub] || strings.HasPrefix(entry.Name(), ".") {
			continue
		}
		if game, ok := windowsGame(sub); ok {
			found = append(found, game)
		}
	}
	return found
}

// isGameFolder tells a game's own folder from one that holds games and maybe a loose program.
func isGameFolder(dir string) bool {
	entries, _ := os.ReadDir(dir)
	var programs, libraries bool
	for _, entry := range entries {
		name := strings.ToLower(entry.Name())
		switch {
		case entry.IsDir():
		case strings.HasPrefix(name, "goggame-") && strings.HasSuffix(name, ".info"):
			return true
		case filepath.Ext(name) == ".dll":
			libraries = true
		case isProgram(name) && !isHelper(name):
			programs = true
			if squash(strings.TrimSuffix(name, filepath.Ext(name))) == squash(filepath.Base(dir)) {
				return true
			}
		}
	}
	return programs && libraries
}

func windowsGame(dir string) (scan.Found, bool) {
	for _, prefix := range []string{"drive_c", "pfx"} {
		if _, err := os.Stat(filepath.Join(dir, prefix)); err == nil {
			return scan.Found{}, false
		}
	}
	// A folder's name has no extension to lose.
	name := nameFromFile(dir + ".exe")
	programs := programsIn(dir)
	choices := fromGOG(programs)
	if len(choices) > 0 {
		name = cmp.Or(gogTitle(filepath.Dir(choices[0].Exec), dir), name)
	}
	programs = slices.DeleteFunc(programs, func(path string) bool {
		return !strings.EqualFold(filepath.Ext(path), ".exe") || isInstaller(path)
	})
	choices = rank(name, programs, choices)
	if len(choices) == 0 {
		return scan.Found{}, false
	}
	first := choices[0]
	game := scan.Found{Name: name, Dir: dir, Exec: first.Exec, Args: first.Args, WorkDir: first.Dir, Platform: library.Windows}
	for _, choice := range choices {
		if !slices.Contains(game.Alternatives, choice.Exec) {
			game.Alternatives = append(game.Alternatives, choice.Exec)
		}
	}
	return game, true
}

// programsIn resolves dir first, as a folder of games can hold links to them.
func programsIn(dir string) []string {
	real, err := filepath.EvalSymlinks(dir)
	if err != nil {
		return nil
	}
	programs := Programs(real)
	for i, path := range programs {
		programs[i] = dir + strings.TrimPrefix(path, real)
	}
	return programs
}

// Installer says whether a file sets a game up rather than being the game.
func Installer(path string) bool {
	if strings.EqualFold(filepath.Ext(path), ".msi") || isInstaller(path) {
		return true
	}
	_, gog := inspectGOG(path)
	return gog
}

func isInstaller(path string) bool {
	name := strings.ToLower(filepath.Base(path))
	return strings.Contains(name, "setup") || strings.Contains(name, "install") || kindOf(path) != ""
}

// gogTitle looks for GOG's info file from a program's folder up to the game's.
func gogTitle(at, dir string) string {
	for ; len(at) >= len(dir); at = filepath.Dir(at) {
		infos, _ := filepath.Glob(filepath.Join(escapeGlob(at), "goggame-*.info"))
		for _, path := range infos {
			if info, ok := parseGOG(path); ok && info.Name != "" {
				return info.Name
			}
		}
	}
	return ""
}

type gogInfo struct {
	Name      string `json:"name"`
	PlayTasks []struct {
		Primary   bool   `json:"isPrimary"`
		Hidden    bool   `json:"isHidden"`
		Type      string `json:"type"`
		Name      string `json:"name"`
		Path      string `json:"path"`
		Arguments string `json:"arguments"`
		Folder    string `json:"workingDir"`
	} `json:"playTasks"`
}

func parseGOG(path string) (gogInfo, bool) {
	var info gogInfo
	stat, err := os.Stat(path)
	if err != nil || stat.Size() > maxInfo {
		return info, false
	}
	data, err := os.ReadFile(path)
	if err != nil || json.Unmarshal(data, &info) != nil {
		return info, false
	}
	return info, true
}
