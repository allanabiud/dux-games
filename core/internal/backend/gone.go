package backend

import (
	"errors"
	"io/fs"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/allanabiud/dux-games/core/internal/launchers"
	"github.com/allanabiud/dux-games/core/internal/library"
)

// launcherCheck is how long what the launchers have installed is taken as it was. Reading them all is too much for
// each time the games are sent, which happens every minute while one runs.
const launcherCheck = 30 * time.Second

type launcherGames struct {
	installed, unsure map[string]bool
	at                time.Time
}

// goneGames has the games that cannot start any more. A missing drive counts too, since there is no telling it apart.
func (b *Backend) goneGames(games []library.Game) map[string]bool {
	gone := map[string]bool{}
	var installed, unsure map[string]bool
	if slices.ContainsFunc(games, func(g library.Game) bool { return g.Launcher != "" }) {
		installed, unsure = b.launcherInstalled()
	}
	for _, game := range games {
		switch {
		case game.Launcher != "":
			kind, _, _ := strings.Cut(game.Launcher, ":")
			gone[game.ID] = !installed[game.Launcher] && !unsure[kind]
		case game.Exec != "":
			_, err := os.Stat(game.Exec)
			gone[game.ID] = errors.Is(err, fs.ErrNotExist)
		}
	}
	return gone
}

func (b *Backend) launcherInstalled() (installed, unsure map[string]bool) {
	b.mu.Lock()
	known := b.launcherGames
	b.mu.Unlock()
	if !known.at.IsZero() && time.Since(known.at) < launcherCheck {
		return known.installed, known.unsure
	}
	known.installed, known.unsure = launchers.Installed()
	known.at = time.Now()
	b.mu.Lock()
	b.launcherGames = known
	b.mu.Unlock()
	return known.installed, known.unsure
}
