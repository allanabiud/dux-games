package backend

import (
	"cmp"
	"context"
	"errors"
	"os"
	"strings"
	"sync"
	"unicode"

	"github.com/allanabiud/dux-games/core/internal/library"
	"github.com/allanabiud/dux-games/core/internal/sgdb"
	"github.com/duxlabs-dev/dux-go/atomicfile"
	"github.com/duxlabs-dev/dux-go/ipc"
	"github.com/duxlabs-dev/dux-go/ipc/params"
	"github.com/duxlabs-dev/dux-go/log"
)

const artWorkers = 3

type artwork struct {
	keyPath       string
	library       *library.Library
	gamesChanged  func()
	statusChanged func()

	mu      sync.Mutex
	client  *sgdb.Client
	pending int
	total   int
	missed  []string
	lastErr string
}

func newArtwork(keyPath string, lib *library.Library, gamesChanged, statusChanged func()) *artwork {
	key, err := os.ReadFile(keyPath)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		log.Warnf("cannot read the SteamGridDB key: %v", err)
	}
	return &artwork{
		keyPath: keyPath, library: lib, gamesChanged: gamesChanged, statusChanged: statusChanged,
		client: sgdb.New(strings.TrimSpace(string(key))),
	}
}

func (a *artwork) api() *sgdb.Client {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.client
}

func (a *artwork) status() map[string]any {
	a.mu.Lock()
	defer a.mu.Unlock()
	return map[string]any{
		"hasKey": a.client.Key != "",
		"busy":   a.pending > 0,
		"done":   a.total - a.pending,
		"total":  a.total,
		"missed": append([]string{}, a.missed...),
		"error":  a.lastErr,
	}
}

// setKey only keeps a key SteamGridDB accepts. An empty key removes the stored one.
func (a *artwork) setKey(ctx context.Context, key string) error {
	key = strings.TrimSpace(key)
	next := *a.api()
	next.Key = key
	if key == "" {
		if err := os.Remove(a.keyPath); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
	} else {
		if _, err := next.Search(ctx, "portal"); err != nil {
			return err
		}
		if err := atomicfile.WriteFileMkdir(a.keyPath, []byte(key+"\n"), 0o600, 0o755); err != nil {
			return err
		}
	}
	a.mu.Lock()
	a.client = &next
	a.lastErr = ""
	a.mu.Unlock()
	a.statusChanged()
	return nil
}

// fetchMissing fills in the artwork the given games lack, in the background. No IDs means every game.
func (a *artwork) fetchMissing(ctx context.Context, ids []string) {
	if a.api().Key == "" {
		return
	}
	wanted := map[string]bool{}
	for _, id := range ids {
		wanted[id] = true
	}
	var jobs []artJob
	for _, game := range a.library.List() {
		if (len(ids) == 0 || wanted[game.ID]) && len(game.Art) < len(sgdb.Kinds) {
			jobs = append(jobs, artJob{game: game, missing: true})
		}
	}
	a.fetch(ctx, jobs)
}

// takeOver copies the artwork that the game's launcher has. What is missing then comes from SteamGridDB.
func (a *artwork) takeOver(game library.Game, art map[string]string) {
	for kind, path := range art {
		data, err := os.ReadFile(path)
		ext := sgdb.ImageExt(data)
		switch {
		case err != nil:
		case ext == "":
			err = errors.New("this is not an image")
		default:
			err = a.library.SetArt(game.ID, kind, ext, data)
		}
		if err != nil {
			log.Warnf("artwork for %s: %v", game.Name, err)
		}
	}
}

// artJob is one game to get artwork for. Picked maps types to the image the user chose, or to nothing for none.
type artJob struct {
	game    library.Game
	picked  map[string]string
	missing bool
}

func (a *artwork) fetch(ctx context.Context, jobs []artJob) {
	if len(jobs) == 0 {
		return
	}
	a.mu.Lock()
	if a.pending == 0 {
		a.total, a.missed, a.lastErr = 0, nil, ""
	}
	a.pending += len(jobs)
	a.total += len(jobs)
	a.mu.Unlock()
	a.statusChanged()

	queue := make(chan artJob, len(jobs))
	for _, job := range jobs {
		queue <- job
	}
	close(queue)
	for range min(artWorkers, len(jobs)) {
		go func() {
			for job := range queue {
				a.finish(job.game, a.fill(ctx, job))
			}
		}()
	}
}

func (a *artwork) finish(game library.Game, err error) {
	a.mu.Lock()
	a.pending--
	switch {
	case errors.Is(err, errNoMatch):
		a.missed = append(a.missed, game.Name)
	case err != nil:
		a.lastErr = err.Error()
		log.Warnf("artwork for %s: %v", game.Name, err)
	}
	a.mu.Unlock()
	a.gamesChanged()
	a.statusChanged()
}

var errNoMatch = errors.New("SteamGridDB does not know this game")

func (a *artwork) fill(ctx context.Context, job artJob) error {
	client, game := a.api(), job.game
	var failure error
	for kind, url := range job.picked {
		if url == "" {
			continue
		}
		if err := a.apply(ctx, game.ID, kind, url); err != nil {
			failure = err
		}
	}
	if !job.missing {
		return failure
	}
	if game.SgdbID == 0 {
		matches, err := client.Search(ctx, game.Name)
		if err != nil {
			return err
		}
		match, ok := bestMatch(game.Name, matches)
		if !ok {
			return errNoMatch
		}
		game.SgdbID = match.ID
		if err := a.library.Update(game.ID, func(g *library.Game) { g.SgdbID = match.ID }); err != nil {
			return err
		}
	}
	for _, kind := range sgdb.Kinds {
		if _, decided := job.picked[kind]; decided || game.Art[kind] != "" {
			continue
		}
		images, err := client.Images(ctx, kind, game.SgdbID)
		if err == nil && len(images) > 0 {
			err = a.apply(ctx, game.ID, kind, images[0].URL)
		}
		if err != nil {
			failure = err
		}
	}
	return failure
}

// suggest is what a game of that name, or that is known to be id, would get. The images are still on SteamGridDB.
func (a *artwork) suggest(ctx context.Context, name string, id int) (int, map[string]sgdb.Image, error) {
	client := a.api()
	if id == 0 {
		matches, err := client.Search(ctx, name)
		if err != nil {
			return 0, nil, err
		}
		match, ok := bestMatch(name, matches)
		if !ok {
			return 0, map[string]sgdb.Image{}, nil
		}
		id = match.ID
	}
	firsts := make([]sgdb.Image, len(sgdb.Kinds))
	failures := make([]error, len(sgdb.Kinds))
	var wg sync.WaitGroup
	for i, kind := range sgdb.Kinds {
		wg.Go(func() {
			images, err := client.Images(ctx, kind, id)
			failures[i] = err
			if len(images) > 0 {
				firsts[i] = images[0]
			}
		})
	}
	wg.Wait()
	art := map[string]sgdb.Image{}
	for i, kind := range sgdb.Kinds {
		if firsts[i].URL != "" {
			art[kind] = firsts[i]
		}
	}
	if len(art) > 0 {
		return id, art, nil
	}
	return id, art, cmp.Or(failures...)
}

func (a *artwork) apply(ctx context.Context, id, kind, url string) error {
	data, ext, err := a.api().Download(ctx, url)
	if err != nil {
		return err
	}
	return a.library.SetArt(id, kind, ext, data)
}

// bestMatch prefers the same title over whatever SteamGridDB ranks first.
func bestMatch(name string, matches []sgdb.Match) (sgdb.Match, bool) {
	for _, match := range matches {
		if plain(match.Name) == plain(name) {
			return match, true
		}
	}
	if len(matches) == 0 {
		return sgdb.Match{}, false
	}
	return matches[0], true
}

func plain(name string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			return unicode.ToLower(r)
		}
		return -1
	}, name)
}

func validKind(kind string) error {
	for _, known := range sgdb.Kinds {
		if kind == known {
			return nil
		}
	}
	return errors.New("unknown artwork type")
}

func (b *Backend) handleArtKey(ctx context.Context, w *ipc.ConnWriter, req ipc.Request, _ *ipc.Subscriber) {
	err := b.art.setKey(ctx, params.StringOpt(req.Params, "key", ""))
	respond(w, req, nil, err)
}

func (b *Backend) handleArtSearch(ctx context.Context, w *ipc.ConnWriter, req ipc.Request, _ *ipc.Subscriber) {
	matches, err := b.art.api().Search(ctx, params.StringOpt(req.Params, "term", ""))
	respond(w, req, map[string]any{"matches": matches}, err)
}

func (b *Backend) handleArtSuggest(ctx context.Context, w *ipc.ConnWriter, req ipc.Request, _ *ipc.Subscriber) {
	id, art, err := b.art.suggest(ctx, params.StringOpt(req.Params, "name", ""), params.IntOpt(req.Params, "sgdbId", 0))
	respond(w, req, map[string]any{"sgdbId": id, "art": art}, err)
}

func (b *Backend) handleArtImages(ctx context.Context, w *ipc.ConnWriter, req ipc.Request, _ *ipc.Subscriber) {
	images, err := b.art.api().Images(ctx, params.StringOpt(req.Params, "kind", ""), params.IntOpt(req.Params, "sgdbId", 0))
	respond(w, req, map[string]any{"images": images}, err)
}

func (b *Backend) handleArtApply(ctx context.Context, w *ipc.ConnWriter, req ipc.Request, _ *ipc.Subscriber) {
	id, kind := params.StringOpt(req.Params, "id", ""), params.StringOpt(req.Params, "kind", "")
	err := validKind(kind)
	if err == nil {
		err = b.art.apply(ctx, id, kind, params.StringOpt(req.Params, "url", ""))
	}
	if sgdbID := params.IntOpt(req.Params, "sgdbId", 0); err == nil && sgdbID != 0 {
		err = b.library.Update(id, func(g *library.Game) { g.SgdbID = sgdbID })
	}
	b.publishGames()
	respond(w, req, nil, err)
}

func (b *Backend) handleArtClear(_ context.Context, w *ipc.ConnWriter, req ipc.Request, _ *ipc.Subscriber) {
	kind := params.StringOpt(req.Params, "kind", "")
	err := validKind(kind)
	if err == nil {
		err = b.library.ClearArt(params.StringOpt(req.Params, "id", ""), kind)
	}
	b.publishGames()
	respond(w, req, nil, err)
}

func (b *Backend) handleArtFetchMissing(_ context.Context, w *ipc.ConnWriter, req ipc.Request, _ *ipc.Subscriber) {
	if b.art.api().Key == "" {
		respond(w, req, nil, sgdb.ErrNoKey)
		return
	}
	b.art.fetchMissing(b.ctx, nil)
	respond(w, req, nil, nil)
}
