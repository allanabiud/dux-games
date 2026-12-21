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
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/duxlabs-dev/dux-go/atomicfile"
)

var ErrNotFound = errors.New("game not found")

const fileVersion = 1

type Game struct {
	ID         string            `json:"id"`
	Name       string            `json:"name"`
	Exec       string            `json:"exec"`
	Args       string            `json:"args,omitempty"`
	Dir        string            `json:"dir,omitempty"`
	Env        map[string]string `json:"env,omitempty"`
	Hidden     bool              `json:"hidden,omitempty"`
	Icon       string            `json:"icon,omitempty"`
	Art        map[string]string `json:"art,omitempty"`
	SgdbID     int               `json:"sgdbId,omitempty"`
	Added      int64             `json:"added"`
	LastPlayed int64             `json:"lastPlayed,omitempty"`
	Playtime   int64             `json:"playtime,omitempty"`
}

func (g Game) clone() Game {
	g.Env = maps.Clone(g.Env)
	g.Art = maps.Clone(g.Art)
	return g
}

type file struct {
	Version int    `json:"version"`
	Games   []Game `json:"games"`
}

type Library struct {
	dir string

	mu    sync.Mutex
	games []Game
}

func Open(dir string) (*Library, error) {
	l := &Library{dir: dir}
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
	g.Name = strings.TrimSpace(g.Name)
	if err := validate(g); err != nil {
		return Game{}, err
	}
	if g.Dir == "" {
		g.Dir = filepath.Dir(g.Exec)
	}
	if g.ID == "" {
		g.ID = newID()
		g.Added = time.Now().Unix()
		g.LastPlayed, g.Playtime, g.Art = 0, 0, nil
		return g, l.change(func(games []Game) ([]Game, error) { return append(games, g.clone()), nil })
	}
	var saved Game
	err := l.Update(g.ID, func(old *Game) {
		old.Name, old.Exec, old.Args, old.Dir = g.Name, g.Exec, g.Args, g.Dir
		old.Env, old.Hidden = maps.Clone(g.Env), g.Hidden
		saved = old.clone()
	})
	return saved, err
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
	data, err := json.MarshalIndent(file{Version: fileVersion, Games: next}, "", "  ")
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
	case !filepath.IsAbs(g.Exec):
		return errors.New("the executable has to be a full path")
	case g.Dir != "" && !filepath.IsAbs(g.Dir):
		return errors.New("the working folder has to be a full path")
	}
	info, err := os.Stat(g.Exec)
	if err != nil {
		return fmt.Errorf("cannot use the executable: %w", err)
	}
	if info.IsDir() {
		return errors.New("the executable is a folder")
	}
	if _, err := SplitArgs(g.Args); err != nil {
		return err
	}
	for key := range g.Env {
		if key == "" || strings.ContainsAny(key, "= \x00") {
			return fmt.Errorf("%q is not a valid environment variable name", key)
		}
	}
	return nil
}

func newID() string {
	raw := make([]byte, 6)
	_, _ = rand.Read(raw)
	return hex.EncodeToString(raw)
}
