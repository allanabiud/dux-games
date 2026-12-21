package backend

import (
	"context"
	"slices"

	"github.com/allanabiud/dux-games/core/internal/launchers"
	"github.com/allanabiud/dux-games/core/internal/library"
	"github.com/allanabiud/dux-games/core/internal/runner"
	"github.com/allanabiud/dux-games/core/internal/scan"
	"github.com/duxlabs-dev/dux-go/ipc"
	"github.com/duxlabs-dev/dux-go/ipc/params"
)

// Less than this is not worth taking over from another launcher.
const leastPlaytime = 60

// importSource is a place games were looked for in, and how many it had.
type importSource struct {
	Kind  string `json:"kind"`
	Path  string `json:"path"`
	Error string `json:"error"`
	New   int    `json:"new"`
	Known int    `json:"known"`
	// Playtime is what the known games were played for there without it being counted here, in seconds.
	Playtime int64 `json:"playtime"`
}

// search collects the games that are not in the library yet, each of them once.
type search struct {
	library []library.Game
	seen    map[string]bool
	sources []importSource
	found   []scan.Found
	// art is the launchers' own artwork of what was found.
	art map[string]map[string]string
}

// handleScan looks through every folder it can read, so that an unplugged drive doesn't keep the others from being scanned.
func (b *Backend) handleScan(_ context.Context, w *ipc.ConnWriter, req ipc.Request, _ *ipc.Subscriber) {
	s := search{library: b.library.List(), seen: map[string]bool{}, sources: []importSource{}, found: []scan.Found{}, art: map[string]map[string]string{}}
	// Launchers know more about their games than their folders tell.
	for _, source := range launchers.Sources() {
		s.addLauncher(source, b.runnerNamed)
	}
	for _, path := range params.StringSlice(req.Params, "folders") {
		s.addFolder(path)
	}
	b.mu.Lock()
	b.foundArt = s.art
	b.mu.Unlock()
	respond(w, req, map[string]any{"sources": s.sources, "found": s.found}, nil)
}

func (s *search) addLauncher(from launchers.Source, runnerNamed func(string) string) {
	source := importSource{Kind: from.Kind, Path: from.Path}
	if from.Err != nil {
		source.Error = from.Err.Error()
	}
	tools := runner.Installed()
	for _, game := range from.Games {
		if known := knownGame(s.library, game); known != nil {
			s.seen[game.Exec] = true
			source.Known++
			source.Playtime += missingPlaytime(*known, from.Kind, game)
			continue
		}
		key := game.Exec + game.Launcher
		if s.seen[key] {
			continue
		}
		s.seen[key] = true
		source.New++
		s.art[key], game.Art = game.Art, nil
		game.Runner = runnerNamed(game.Runner)
		game.Tools = slices.DeleteFunc(game.Tools, func(tool string) bool { return !tools[tool] })
		s.found = append(s.found, scan.Found{
			Place: from.Path, Icon: game.Icon, Name: game.Name, Dir: game.Dir, Exec: game.Exec, Platform: game.Platform, Alternatives: []string{}, Source: from.Kind, Game: &game,
		})
	}
	if source.New+source.Known > 0 || source.Error != "" {
		s.sources = append(s.sources, source)
	}
}

func (s *search) addFolder(path string) {
	dir, games, err := scanFolder(path)
	if slices.ContainsFunc(s.sources, func(s importSource) bool { return s.Path == dir }) {
		return
	}
	source := importSource{Kind: "folder", Path: dir}
	if err != nil {
		source.Error = err.Error()
	}
	for _, game := range games {
		// A game counts as known whichever of its launchers it was added with.
		inLibrary := func(path string) bool {
			return slices.ContainsFunc(s.library, func(g library.Game) bool { return g.Exec == path })
		}
		switch {
		case slices.ContainsFunc(game.Alternatives, inLibrary):
			source.Known++
		// Folders can lie inside each other.
		case s.seen[game.Exec], slices.ContainsFunc(game.Alternatives, func(path string) bool { return s.seen[path] }):
		default:
			source.New++
			game.Place = dir
			s.found = append(s.found, game)
		}
		s.seen[game.Exec] = true
	}
	s.sources = append(s.sources, source)
}

func knownGame(games []library.Game, game library.Game) *library.Game {
	i := slices.IndexFunc(games, func(g library.Game) bool { return g.Exec == game.Exec && g.Launcher == game.Launcher })
	if i < 0 {
		return nil
	}
	return &games[i]
}

// missingPlaytime leaves out games that start through the launcher, since both count those.
func missingPlaytime(known library.Game, launcher string, there library.Game) int64 {
	missing := known.Uncounted(launcher, there.Playtime)
	if known.Launcher != "" || missing < leastPlaytime {
		return 0
	}
	return missing
}

// runnerNamed finds the build another launcher uses, or leaves the choice to the default.
func (b *Backend) runnerNamed(name string) string {
	for _, r := range b.compat.List() {
		if r.Name == name || r.ID == name {
			return r.ID
		}
	}
	return ""
}

// handlePlaytime takes over what the games in the library were played for in another launcher.
func (b *Backend) handlePlaytime(_ context.Context, w *ipc.ConnWriter, req ipc.Request, _ *ipc.Subscriber) {
	kind, path := params.StringOpt(req.Params, "kind", ""), params.StringOpt(req.Params, "path", "")
	added := int64(0)
	for _, source := range launchers.Sources() {
		if source.Kind != kind || source.Path != path {
			continue
		}
		for _, game := range source.Games {
			known := knownGame(b.library.List(), game)
			if known == nil {
				continue
			}
			missing := missingPlaytime(*known, kind, game)
			if missing == 0 {
				continue
			}
			if err := b.library.AddPlaytime(known.ID, kind, game.Playtime, game.LastPlayed); err != nil {
				respond(w, req, nil, err)
				return
			}
			added += missing
		}
	}
	b.publishGames()
	respond(w, req, map[string]any{"added": added}, nil)
}
