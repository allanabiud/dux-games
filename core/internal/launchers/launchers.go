// Package launchers reads the games other launchers have, and starts the ones that only run through those.
package launchers

import (
	"cmp"
	"errors"
	"os"
	"path/filepath"
	"strings"

	"github.com/allanabiud/dux-games/core/internal/library"
)

const (
	Lutris = "lutris"
	Steam  = "steam"
)

var errGone = errors.New("its launcher does not have this game any more")

// Source is one launcher's data, and the installed games in it.
type Source struct {
	Kind  string
	Path  string
	Games []library.Game
	Err   error
}

// Start is the command that asks a launcher for a game, and an expression that finds the game's process.
type Start struct {
	Command []string
	Process string
}

// Sources has the launchers that were found. A runner in their games is a name, not yet one of ours.
func Sources() []Source {
	return append(steamSources(), lutrisSources()...)
}

// Through is how a game starts that belongs to a launcher.
func Through(launcher string) (Start, error) {
	kind, id, _ := strings.Cut(launcher, ":")
	switch kind {
	case Lutris:
		return startLutris(id)
	case Steam:
		return startSteam(id)
	}
	return Start{}, errGone
}

// Artwork is what a launcher already has for a game, by type.
func Artwork(launcher string) map[string]string {
	kind, id, _ := strings.Cut(launcher, ":")
	if kind != Steam || !steamID.MatchString(id) {
		return nil
	}
	for _, s := range steamInstalls() {
		if art := s.artwork(id); len(art) > 0 {
			return art
		}
	}
	return nil
}

func dataHome() string { return baseDir("XDG_DATA_HOME", ".local/share") }

func configHome() string { return baseDir("XDG_CONFIG_HOME", ".config") }

func baseDir(variable, fallback string) string {
	return cmp.Or(os.Getenv(variable), filepath.Join(homeDir(), fallback))
}

func homeDir() string {
	home, _ := os.UserHomeDir()
	return home
}

func expandHome(path string) string {
	if path == "~" || strings.HasPrefix(path, "~/") {
		return filepath.Join(homeDir(), path[1:])
	}
	return path
}

func isFile(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.Mode().IsRegular()
}

func isDir(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}
