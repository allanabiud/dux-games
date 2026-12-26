package library

import (
	"cmp"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// What a folder migration is about: where games are installed, or the prefixes of Windows games.
const (
	MoveInstall = "install"
	MovePrefix  = "prefix"
)

const foldersOffered = 8

var errSameFolder = errors.New("the folders are the same")

// Folder is one that games point into, offered as one that may have been moved.
type Folder struct {
	Path    string `json:"path"`
	Games   int    `json:"games"`
	Missing int    `json:"missing"`
}

// Move is what migrating a folder does for one game.
type Move struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	From       string `json:"from"`
	To         string `json:"to"`
	Found      bool   `json:"found"`
	LastPlayed int64  `json:"lastPlayed,omitempty"`
}

// movedPath is the folder of the game that a migration of that kind is about, if it has one.
func movedPath(g Game, kind string) string {
	switch {
	case g.Launcher != "":
		return ""
	case kind == MoveInstall && g.Dir != "":
		return g.Dir
	case kind == MoveInstall && g.Exec != "":
		return filepath.Dir(g.Exec)
	case kind == MovePrefix && g.Platform == Windows:
		return g.Prefix
	}
	return ""
}

// Missing counts the games whose folder of that kind is not there.
func Missing(games []Game, kind string) int {
	n := 0
	for _, g := range games {
		if path := movedPath(g, kind); path != "" && !exists(path) {
			n++
		}
	}
	return n
}

// Folders offers the folders that may have been moved: the topmost missing one above a game's folder, or the one
// holding it. Those with missing games come first.
func Folders(games []Game, kind string) []Folder {
	found := map[string]*Folder{}
	var paths []string
	for _, g := range games {
		path := movedPath(g, kind)
		if path == "" {
			continue
		}
		paths = append(paths, path)
		dir := movedFolder(path)
		if found[dir] == nil {
			found[dir] = &Folder{Path: dir}
		}
	}
	out := make([]Folder, 0, len(found))
	for _, folder := range found {
		for _, path := range paths {
			if !within(path, folder.Path) {
				continue
			}
			folder.Games++
			if !exists(path) {
				folder.Missing++
			}
		}
		out = append(out, *folder)
	}
	slices.SortFunc(out, func(a, b Folder) int {
		return cmp.Or(b.Missing-a.Missing, b.Games-a.Games, strings.Compare(a.Path, b.Path))
	})
	return out[:min(len(out), foldersOffered)]
}

func movedFolder(path string) string {
	if exists(path) {
		return filepath.Dir(path)
	}
	for {
		parent := filepath.Dir(path)
		if parent == path || exists(parent) {
			return path
		}
		path = parent
	}
}

// Moves lists the games with a folder of that kind in from, and whether they are found where it is now.
func Moves(games []Game, kind, from, to string) []Move {
	from, to = filepath.Clean(from), filepath.Clean(to)
	out := []Move{}
	for _, g := range games {
		path := movedPath(g, kind)
		if !within(path, from) {
			continue
		}
		check := path
		if kind == MoveInstall && g.Exec != "" {
			check = g.Exec
		}
		out = append(out, Move{ID: g.ID, Name: g.Name, From: path, To: rebase(path, from, to), Found: exists(rebase(check, from, to)), LastPlayed: g.LastPlayed})
	}
	slices.SortFunc(out, func(a, b Move) int { return strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)) })
	return out
}

func rebase(path, from, to string) string {
	if !within(path, from) {
		return path
	}
	rel, err := filepath.Rel(from, path)
	if err != nil {
		return path
	}
	return filepath.Join(to, rel)
}

func exists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

// Migrate points the games to where from is now. Every path of theirs inside it follows, since all of it moved.
func (l *Library) Migrate(ids []string, from, to string) (int, error) {
	from, to = filepath.Clean(from), filepath.Clean(to)
	switch {
	case !filepath.IsAbs(from) || !filepath.IsAbs(to):
		return 0, errors.New("the folders need full paths")
	case from == to:
		return 0, errSameFolder
	}
	return l.updateEach(ids, func(g *Game) {
		g.Exec, g.Dir, g.Prefix = rebase(g.Exec, from, to), rebase(g.Dir, from, to), rebase(g.Prefix, from, to)
		g.Icon = rebase(g.Icon, from, to)
	})
}

// SetRunner gives the Windows games another runner. An empty one leaves them to the default.
func (l *Library) SetRunner(ids []string, runner string) (int, error) {
	return l.updateEach(ids, func(g *Game) {
		if g.Platform == Windows && g.Launcher == "" {
			g.Runner = runner
		}
	})
}

// updateEach changes the games of ids in one write and says how many there were.
func (l *Library) updateEach(ids []string, edit func(*Game)) (int, error) {
	n := 0
	err := l.change(func(games []Game) ([]Game, error) {
		for i, g := range games {
			if !slices.Contains(ids, g.ID) {
				continue
			}
			edited := g.clone()
			edit(&edited)
			games[i] = edited
			n++
		}
		return games, nil
	})
	return n, err
}
