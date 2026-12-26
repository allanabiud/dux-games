// Package library stores the games the user added and the artwork files that belong to them.
package library

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/duxlabs-dev/dux-go/atomicfile"
)

var ErrNotFound = errors.New("game not found")

var launcherID = regexp.MustCompile(`^(lutris|steam|heroic):[^\s/]+$`)

var dllName = regexp.MustCompile(`^\*?[A-Za-z0-9_.+-]+$`)

const (
	fileVersion = 2
	// Version 1 has no Windows games. Without any, the file stays readable for v0.1.0.
	linuxOnlyVersion = 1

	Windows = "windows"

	GameMode  = "gamemode"
	Gamescope = "gamescope"
	MangoHud  = "mangohud"
)

type Game struct {
	ID          string            `json:"id"`
	Name        string            `json:"name"`
	Exec        string            `json:"exec"`
	Args        string            `json:"args,omitempty"`
	Dir         string            `json:"dir,omitempty"`
	Env         map[string]string `json:"env,omitempty"`
	Hidden      bool              `json:"hidden,omitempty"`
	Favorite    bool              `json:"favorite,omitempty"`
	Collections []string          `json:"collections,omitempty"`
	// SteamRuntime starts a Linux game in Steam's runtime, for one that misses libraries on the system.
	SteamRuntime bool `json:"steamRuntime,omitempty"`
	// NoFixes keeps Proton from using what umu knows about the game.
	NoFixes bool `json:"noFixes,omitempty"`
	// NoDXVK keeps Wine drawing Direct3D itself.
	NoDXVK bool `json:"noDxvk,omitempty"`
	// Wrapper is a command that gets the game's own as its arguments, and Gamescope the options for that tool.
	Wrapper   string   `json:"wrapper,omitempty"`
	Tools     []string `json:"tools,omitempty"`
	Gamescope string   `json:"gamescope,omitempty"`
	// Platform is empty for Linux games. The other three are only used by Windows games.
	Platform   string            `json:"platform,omitempty"`
	Runner     string            `json:"runner,omitempty"`
	Prefix     string            `json:"prefix,omitempty"`
	Dlls       map[string]string `json:"dlls,omitempty"`
	Icon       string            `json:"icon,omitempty"`
	Art        map[string]string `json:"art,omitempty"`
	SgdbID     int               `json:"sgdbId,omitempty"`
	Added      int64             `json:"added"`
	LastPlayed int64             `json:"lastPlayed,omitempty"`
	Playtime   int64             `json:"playtime,omitempty"`
	// Launcher is the other launcher this game only starts through, and its ID there: "lutris:12". It has no Exec then.
	Launcher string `json:"launcher,omitempty"`
	// Counted is the playtime that was already taken over from each launcher, in seconds.
	Counted map[string]int64 `json:"counted,omitempty"`
}

func (g Game) clone() Game {
	g.Env = maps.Clone(g.Env)
	g.Art = maps.Clone(g.Art)
	g.Dlls = maps.Clone(g.Dlls)
	g.Tools = slices.Clone(g.Tools)
	g.Counted = maps.Clone(g.Counted)
	g.Collections = slices.Clone(g.Collections)
	return g
}

type file struct {
	Version int    `json:"version"`
	Games   []Game `json:"games"`
}

type Library struct {
	// PrefixDir is where new prefixes go. Empty is the library's own folder.
	PrefixDir func() string

	dir string

	mu    sync.Mutex
	games []Game
}

func Open(dir string) (*Library, error) {
	l := &Library{dir: dir, PrefixDir: func() string { return "" }}
	data, err := os.ReadFile(l.path())
	if errors.Is(err, os.ErrNotExist) {
		return l, nil
	}
	if err != nil {
		return nil, err
	}
	var f file
	if err := json.Unmarshal(data, &f); err != nil {
		return nil, fmt.Errorf("read %s: %w", l.path(), err)
	}
	if f.Version > fileVersion {
		return nil, fmt.Errorf("%s was written by a newer version", l.path())
	}
	l.games = f.Games
	return l, nil
}

// ReplaceWith runs put, which replaces library.json, and reads it again. Nothing is saved meanwhile.
func (l *Library) ReplaceWith(put func() error) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	if err := put(); err != nil {
		return err
	}
	fresh, err := Open(l.dir)
	if err != nil {
		return err
	}
	l.games = fresh.games
	return nil
}

func (l *Library) path() string { return filepath.Join(l.dir, "library.json") }

func (l *Library) artDir(id string) string { return filepath.Join(l.dir, "art", id) }

func (l *Library) List() []Game {
	l.mu.Lock()
	defer l.mu.Unlock()
	out := make([]Game, 0, len(l.games))
	for _, g := range l.games {
		out = append(out, g.clone())
	}
	return out
}

func (l *Library) Get(id string) (Game, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	i := l.index(id)
	if i < 0 {
		return Game{}, ErrNotFound
	}
	return l.games[i].clone(), nil
}

// Save adds the game when it has no ID, otherwise it replaces the fields the user can edit.
func (l *Library) Save(g Game) (Game, error) {
	if g.ID == "" {
		return l.Add(newID(), g)
	}
	if err := l.complete(&g); err != nil {
		return Game{}, err
	}
	var saved Game
	err := l.Update(g.ID, func(old *Game) {
		old.Name, old.Exec, old.Args, old.Dir = g.Name, g.Exec, g.Args, g.Dir
		old.Env, old.Hidden, old.NoFixes, old.NoDXVK = maps.Clone(g.Env), g.Hidden, g.NoFixes, g.NoDXVK
		old.Wrapper, old.Tools, old.Gamescope = g.Wrapper, slices.Clone(g.Tools), g.Gamescope
		old.Launcher, old.SteamRuntime = g.Launcher, g.SteamRuntime && g.Platform != Windows
		old.Platform, old.Runner, old.Prefix, old.Dlls = g.Platform, g.Runner, g.Prefix, maps.Clone(g.Dlls)
		saved = old.clone()
	})
	return saved, err
}

// Add takes the ID that NewPrefix gave, for a game that had its prefix before it was in the library.
func (l *Library) Add(id string, g Game) (Game, error) {
	g.ID = id
	if err := l.complete(&g); err != nil {
		return Game{}, err
	}
	g.Added = time.Now().Unix()
	g.LastPlayed, g.Playtime, g.Counted, g.Art = 0, 0, nil, nil
	return g, l.change(func(games []Game) ([]Game, error) { return append(games, g.clone()), nil })
}

// NewPrefix names the prefix of a game that is yet to be installed.
func (l *Library) NewPrefix(name string) (id, prefix string) {
	g := Game{ID: newID(), Name: name, Platform: Windows}
	l.setPrefix(&g)
	return g.ID, g.Prefix
}

func (l *Library) complete(g *Game) error {
	g.Name = strings.TrimSpace(g.Name)
	if err := validate(*g); err != nil {
		return err
	}
	if g.Dir == "" && g.Launcher == "" {
		g.Dir = filepath.Dir(g.Exec)
	}
	l.setPrefix(g)
	return nil
}

func (l *Library) Update(id string, edit func(*Game)) error {
	return l.change(func(games []Game) ([]Game, error) {
		i := slices.IndexFunc(games, func(g Game) bool { return g.ID == id })
		if i < 0 {
			return nil, ErrNotFound
		}
		edited := games[i].clone()
		edit(&edited)
		games[i] = edited
		return games, nil
	})
}

// AddPlaytime takes over what was played in another launcher, in all so far. What was counted before is left out.
func (l *Library) AddPlaytime(id, launcher string, total, lastPlayed int64) error {
	return l.Update(id, func(g *Game) {
		g.Playtime += g.Uncounted(launcher, total)
		g.LastPlayed = max(g.LastPlayed, lastPlayed)
		if g.Counted == nil {
			g.Counted = map[string]int64{}
		}
		g.Counted[launcher] = max(g.Counted[launcher], total)
	})
}

// Uncounted is how much of the time played in another launcher is missing here.
func (g Game) Uncounted(launcher string, total int64) int64 {
	return max(0, total-g.Counted[launcher])
}

func (l *Library) setPrefix(g *Game) {
	switch {
	case g.Platform != Windows, g.Launcher != "":
		g.Runner, g.Prefix, g.Dlls = "", "", nil
	case g.Prefix == "":
		dir := l.PrefixDir()
		if !filepath.IsAbs(dir) {
			dir = filepath.Join(l.dir, "prefixes")
		}
		g.Prefix = filepath.Join(dir, FolderName(g))
	}
}

// SharingPrefix lists the other games whose prefix is the game's or inside it, which deleting it would take too.
func (l *Library) SharingPrefix(id string) []Game {
	games := l.List()
	i := slices.IndexFunc(games, func(g Game) bool { return g.ID == id })
	if i < 0 || games[i].Prefix == "" {
		return nil
	}
	return slices.DeleteFunc(games, func(g Game) bool { return g.ID == id || !within(g.Prefix, games[i].Prefix) })
}

func within(path, dir string) bool {
	rel, err := filepath.Rel(dir, path)
	return path != "" && err == nil && rel != ".." && !strings.HasPrefix(rel, "../")
}

// FolderName lets people recognise the folder, the ID behind it keeps it apart from others.
func FolderName(g *Game) string { return slug(g.Name) + "-" + g.ID }

func slug(name string) string {
	words := strings.FieldsFunc(strings.ToLower(name), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) })
	joined := []rune(strings.Join(words, "-"))
	if len(joined) == 0 {
		return "game"
	}
	return strings.Trim(string(joined[:min(len(joined), 40)]), "-")
}

// Remove forgets the game and its artwork. The game's own files are never touched.
func (l *Library) Remove(id string) error {
	err := l.change(func(games []Game) ([]Game, error) {
		i := slices.IndexFunc(games, func(g Game) bool { return g.ID == id })
		if i < 0 {
			return nil, ErrNotFound
		}
		return slices.Delete(games, i, i+1), nil
	})
	if err != nil {
		return err
	}
	return os.RemoveAll(l.artDir(id))
}

// SetArt stores the image and drops the one it replaces. A new name per image keeps the UI from showing a cached one.
func (l *Library) SetArt(id, kind, ext string, data []byte) error {
	if _, err := l.Get(id); err != nil {
		return err
	}
	path := filepath.Join(l.artDir(id), kind+"-"+newID()+ext)
	if err := atomicfile.WriteFileMkdir(path, data, 0o644, 0o755); err != nil {
		return err
	}
	if err := l.replaceArt(id, kind, path); err != nil {
		_ = os.Remove(path)
		return err
	}
	return nil
}

func (l *Library) ClearArt(id, kind string) error { return l.replaceArt(id, kind, "") }

// MoveArt points the artwork kept in the art folder of one data folder to that of another, where it was moved.
func (l *Library) MoveArt(from, to string) error {
	from, to = filepath.Join(from, "art"), filepath.Join(to, "art")
	return l.change(func(games []Game) ([]Game, error) {
		for i, g := range games {
			art := maps.Clone(g.Art)
			for kind, path := range art {
				if within(path, from) {
					rel, _ := filepath.Rel(from, path)
					art[kind] = filepath.Join(to, rel)
				}
			}
			games[i].Art = art
		}
		return games, nil
	})
}

// DropMissingArt forgets the artwork in dir that is not there, so it can be fetched again.
func (l *Library) DropMissingArt(dir string) error {
	return l.change(func(games []Game) ([]Game, error) {
		for i, g := range games {
			art := maps.Clone(g.Art)
			maps.DeleteFunc(art, func(_, path string) bool {
				_, err := os.Stat(path)
				return within(path, dir) && err != nil
			})
			games[i].Art = art
		}
		return games, nil
	})
}

func (l *Library) replaceArt(id, kind, path string) error {
	previous := ""
	err := l.Update(id, func(g *Game) {
		previous = g.Art[kind]
		if path == "" {
			delete(g.Art, kind)
			return
		}
		if g.Art == nil {
			g.Art = map[string]string{}
		}
		g.Art[kind] = path
	})
	if err != nil {
		return err
	}
	if previous != "" && filepath.Dir(previous) == l.artDir(id) {
		_ = os.Remove(previous)
	}
	return nil
}

func (l *Library) index(id string) int {
	return slices.IndexFunc(l.games, func(g Game) bool { return g.ID == id })
}

// change applies edit to a copy, so a failed write leaves memory and disk in agreement.
func (l *Library) change(edit func([]Game) ([]Game, error)) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	next, err := edit(slices.Clone(l.games))
	if err != nil {
		return err
	}
	version := linuxOnlyVersion
	if slices.ContainsFunc(next, func(g Game) bool { return g.Platform == Windows || g.Launcher != "" }) {
		version = fileVersion
	}
	data, err := json.MarshalIndent(file{Version: version, Games: next}, "", "  ")
	if err != nil {
		return err
	}
	if err := atomicfile.WriteFileMkdir(l.path(), append(data, '\n'), 0o600, 0o700); err != nil {
		return err
	}
	l.games = next
	return nil
}

func validate(g Game) error {
	switch {
	case g.Name == "":
		return errors.New("a game needs a name")
	case g.Launcher != "":
		if !launcherID.MatchString(g.Launcher) {
			return fmt.Errorf("unknown launcher %q", g.Launcher)
		}
		return nil
	case !filepath.IsAbs(g.Exec):
		return errors.New("the executable has to be a full path")
	case g.Dir != "" && !filepath.IsAbs(g.Dir):
		return errors.New("the working folder has to be a full path")
	case g.Platform != "" && g.Platform != Windows:
		return fmt.Errorf("unknown platform %q", g.Platform)
	case g.Platform == Windows && !IsWindowsProgram(g.Exec):
		return errors.New("a Windows game starts with an .exe or .bat file")
	case g.Prefix != "" && !filepath.IsAbs(g.Prefix):
		return errors.New("the prefix has to be a full path")
	}
	info, err := os.Stat(g.Exec)
	if err != nil {
		return fmt.Errorf("cannot use the executable: %w", err)
	}
	if info.IsDir() {
		return errors.New("the executable is a folder")
	}
	for _, line := range []string{g.Args, g.Wrapper, g.Gamescope} {
		if _, err := SplitArgs(line); err != nil {
			return err
		}
	}
	for _, tool := range g.Tools {
		if !slices.Contains([]string{GameMode, Gamescope, MangoHud}, tool) {
			return fmt.Errorf("unknown tool %q", tool)
		}
	}
	for key := range g.Env {
		if key == "" || strings.ContainsAny(key, "= \x00") {
			return fmt.Errorf("%q is not a valid environment variable name", key)
		}
	}
	for name, order := range g.Dlls {
		if !IsDLLName(name) {
			return fmt.Errorf("%q is not a valid DLL name", name)
		}
		if !slices.Contains([]string{"n,b", "b,n", "n", "b", ""}, order) {
			return fmt.Errorf("%q does not say which %s to load", order, name)
		}
	}
	return nil
}

// IsWindowsProgram is whether Windows would start a file of this name.
func IsWindowsProgram(path string) bool {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".exe", ".bat", ".cmd":
		return true
	}
	return false
}

// IsDLLName also takes the star that Wine knows for DLLs loaded by path.
func IsDLLName(name string) bool { return dllName.MatchString(name) }

func newID() string {
	raw := make([]byte, 6)
	_, _ = rand.Read(raw)
	return hex.EncodeToString(raw)
}
