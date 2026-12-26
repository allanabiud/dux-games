package saves

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"maps"
	"math"
	"net/http"
	"os"
	"os/user"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/allanabiud/dux-games/core/internal/library"
	"github.com/duxlabs-dev/dux-go/atomicfile"
)

// Chose none marks a game the user said the manifest has wrong, so it is not looked for again.
const choseNone = "-"

var (
	ErrNotSupported = errors.New("saves are only found for games that Dux Games starts itself")
	ErrOutside      = errors.New("choose a folder in your home folder, the game's folder or its prefix")
	ErrWholeHome    = errors.New("choose the game's own folder, not the whole home folder")
)

// Manager finds and backs up the saves of the library's games.
type Manager struct {
	Store
	manifest string
	index    string
	choices  string
	folders  string
	URL      string
	Client   *http.Client
	home     string
	user     string

	mu sync.Mutex
	// downloading is held by the one download of the manifest at a time.
	downloading sync.Mutex
}

// Report is what is known about a game's saves.
type Report struct {
	// Entry is the game's name in the manifest, empty when it has none.
	Entry    string   `json:"entry"`
	By       string   `json:"by"`
	Files    []File   `json:"files"`
	Bytes    int64    `json:"bytes"`
	Registry bool     `json:"registry"`
	Backups  []Backup `json:"backups"`
	// Waiting is set for a Windows game whose prefix is not made yet.
	Waiting bool `json:"waiting"`
	// Covered is whether the entry has paths for this kind of game, Linux or Windows.
	Covered bool     `json:"covered"`
	Folders []Folder `json:"folders"`
	// Where are the folders looked in, with what each holds.
	Where []Place `json:"where"`
	// Start is where to look for a folder to add.
	Start string `json:"start"`
}

// Folder is one the user added to a game's saves.
type Folder struct {
	Logical string `json:"logical"`
	Path    string `json:"path"`
}

type found struct {
	Match
	// Exec tells when the game moved, which may change what it is found as.
	Exec string `json:"exec"`
}

type index struct {
	// Manifest is the version of the manifest the games were found in.
	Manifest string           `json:"manifest"`
	Games    map[string]found `json:"games"`
}

func New(dataDir, cacheDir string) *Manager {
	home, _ := os.UserHomeDir()
	name := os.Getenv("USER")
	if u, err := user.Current(); err == nil {
		name = u.Username
	}
	return &Manager{
		Store:    Store{Dir: filepath.Join(dataDir, "saves")},
		manifest: ManifestPath(cacheDir),
		index:    filepath.Join(cacheDir, "save-matches.json"),
		choices:  filepath.Join(dataDir, "saves", "choices.json"),
		folders:  filepath.Join(dataDir, "saves", "folders.json"),
		URL:      ManifestURL,
		Client:   &http.Client{Timeout: 2 * time.Minute},
		home:     home,
		user:     name,
	}
}

func supported(g library.Game) bool {
	return g.Launcher == "" && g.Exec != ""
}

// Find reports where a game's saves are and its backups.
func (m *Manager) Find(ctx context.Context, g library.Game) (Report, error) {
	if !supported(g) {
		return Report{}, ErrNotSupported
	}
	matches, err := m.matchAll(ctx, []library.Game{g})
	if err != nil {
		return Report{}, err
	}
	return m.report(g, matches[g.ID])
}

// Failure is a game whose saves could not be backed up, and why.
type Failure struct {
	Game  string `json:"game"`
	Error string `json:"error"`
}

// BackUpAll backs up the saves of every game that has some. It reports how many backups it made and the games it could
// not back up; the error is for not getting to the games at all. progress hears how many of them are done.
func (m *Manager) BackUpAll(ctx context.Context, games []library.Game, kind string, keep int, progress func(done, total int)) (int, []Failure, error) {
	games = slices.DeleteFunc(slices.Clone(games), func(g library.Game) bool { return !supported(g) })
	matches, err := m.matchAll(ctx, games)
	if err != nil {
		return 0, nil, err
	}
	made := 0
	failed := []Failure{}
	for i, g := range games {
		if progress != nil {
			progress(i, len(games))
		}
		report, err := m.report(g, matches[g.ID])
		if err == nil {
			var saved bool
			_, saved, err = m.Save(g.ID, g.Name, report.Entry, kind, report.Files, keep, time.Now())
			if saved {
				made++
			}
		}
		if err != nil && !errors.Is(err, ErrNoSaves) {
			failed = append(failed, Failure{Game: g.Name, Error: err.Error()})
		}
	}
	return made, failed, nil
}

func (m *Manager) report(g library.Game, match Match) (Report, error) {
	var err error
	report := Report{Entry: match.Name, By: match.By, Registry: len(match.Entry.Registry) > 0, Folders: []Folder{}}
	game := GameOf(g)
	places := game.Places(m.home, m.user)
	report.Waiting = game.Windows && places["<home>"] == ""
	report.Covered = game.Covered(match.Entry)
	report.Start = places["<xdgData>"]
	if game.Windows {
		report.Start = places["<home>"]
	}
	entry := Entry{Files: maps.Clone(match.Entry.Files)}
	if entry.Files == nil {
		entry.Files = map[string]Rule{}
	}
	for _, logical := range m.readFolders()[g.ID] {
		start, ok := leading(logical)
		if !ok {
			continue
		}
		rest := strings.TrimPrefix(logical, start)
		entry.Files[start+escape(rest)] = Rule{Tags: []string{tagSave}}
		shown := ""
		if root := places[start]; root != "" {
			shown = filepath.Join(root, filepath.FromSlash(rest))
		}
		report.Folders = append(report.Folders, Folder{Logical: logical, Path: shown})
	}
	report.Files = game.Files(entry, places)
	report.Where = game.Where(entry, places, report.Files)
	for _, f := range report.Files {
		report.Bytes += f.Size
	}
	report.Backups, err = m.List(g.ID)
	if report.Backups == nil {
		report.Backups = []Backup{}
	}
	if report.Files == nil {
		report.Files = []File{}
	}
	return report, err
}

// BackUp saves a game's saves if they changed since the last backup, and reports whether it made one.
func (m *Manager) BackUp(ctx context.Context, g library.Game, kind string, keep int) (bool, error) {
	report, err := m.Find(ctx, g)
	if err != nil {
		return false, err
	}
	_, made, err := m.Save(g.ID, g.Name, report.Entry, kind, report.Files, keep, time.Now())
	return made, err
}

// Restore puts a backup back, after backing up the saves it replaces.
func (m *Manager) Restore(ctx context.Context, g library.Game, file string, keep int) (int, error) {
	if !supported(g) {
		return 0, ErrNotSupported
	}
	// Pruning now could take the backup being put back; the next backup prunes.
	if _, err := m.BackUp(ctx, g, KindRestore, math.MaxInt); err != nil && !errors.Is(err, ErrNoSaves) {
		return 0, err
	}
	return m.Store.Restore(g.ID, file, GameOf(g).Places(m.home, m.user))
}

// Search lists the manifest's games by title, for choosing the right one.
func (m *Manager) Search(ctx context.Context, query string) ([]string, error) {
	if err := m.fetch(ctx); err != nil {
		return nil, err
	}
	f, err := os.Open(m.manifest)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return Search(f, query, 20)
}

// Choose sets the manifest's game for one of the library. Empty goes back to finding it, and "-" to none at all.
func (m *Manager) Choose(id, name string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	choices := m.readChoices()
	switch name {
	case "":
		delete(choices, id)
	default:
		choices[id] = name
	}
	idx := m.readIndex()
	delete(idx.Games, id)
	if err := m.writeIndex(idx); err != nil {
		return err
	}
	data, err := json.Marshal(choices)
	if err != nil {
		return err
	}
	return atomicfile.WriteFileMkdir(m.choices, data, 0o600, 0o700)
}

// AddFolder adds a folder to a game's saves, for one the manifest does not know.
func (m *Manager) AddFolder(g library.Game, folder string) error {
	if !supported(g) {
		return ErrNotSupported
	}
	logical, err := Logical(folder, GameOf(g).Places(m.home, m.user))
	if err != nil {
		return err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	folders := m.readFolders()
	if slices.Contains(folders[g.ID], logical) {
		return nil
	}
	folders[g.ID] = append(folders[g.ID], logical)
	return m.writeFolders(folders)
}

// RemoveFolder takes a folder the user added out of a game's saves. What was backed up from it stays.
func (m *Manager) RemoveFolder(id, logical string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	folders := m.readFolders()
	folders[id] = slices.DeleteFunc(folders[id], func(f string) bool { return f == logical })
	if len(folders[id]) == 0 {
		delete(folders, id)
	}
	return m.writeFolders(folders)
}

// Forget drops what was found for a game that is gone, and the folders added to it. Its backups stay.
func (m *Manager) Forget(id string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	idx := m.readIndex()
	if _, ok := idx.Games[id]; ok {
		delete(idx.Games, id)
		_ = m.writeIndex(idx)
	}
	if folders := m.readFolders(); folders[id] != nil {
		delete(folders, id)
		_ = m.writeFolders(folders)
	}
}

// Rematch forgets every game's match, after the chosen entries changed from elsewhere, such as a restored backup.
func (m *Manager) Rematch() error {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.writeIndex(index{})
}

func (m *Manager) readFolders() map[string][]string {
	folders := map[string][]string{}
	if data, err := os.ReadFile(m.folders); err == nil {
		_ = json.Unmarshal(data, &folders)
	}
	return folders
}

func (m *Manager) writeFolders(folders map[string][]string) error {
	data, err := json.Marshal(folders)
	if err != nil {
		return err
	}
	return atomicfile.WriteFileMkdir(m.folders, data, 0o600, 0o700)
}

// Ready is whether a copy of the manifest is here, so that nothing waits for the download.
func (m *Manager) Ready() bool {
	return exists(m.manifest)
}

// fetch waits only for the first download. With a copy here, it checks for a newer one in the background.
func (m *Manager) fetch(ctx context.Context) error {
	if m.Ready() {
		if !Fresh(m.manifest) && m.downloading.TryLock() {
			go func() {
				defer m.downloading.Unlock()
				_, _ = Update(context.Background(), m.Client, m.URL, m.manifest)
			}()
		}
		return nil
	}
	m.downloading.Lock()
	defer m.downloading.Unlock()
	if m.Ready() {
		return nil
	}
	_, err := Update(ctx, m.Client, m.URL, m.manifest)
	return err
}

// version names the copy of the manifest: its ETag, which stays when it is checked and has not changed.
func (m *Manager) version() (string, error) {
	if tag, err := os.ReadFile(m.manifest + ".etag"); err == nil && len(tag) > 0 {
		return string(tag), nil
	}
	info, err := os.Stat(m.manifest)
	if err != nil {
		return "", err
	}
	return info.ModTime().UTC().Format(time.RFC3339Nano), nil
}

// matchAll finds the games in the manifest, once for each copy of the manifest unless a game moves, and all in one
// reading of it.
func (m *Manager) matchAll(ctx context.Context, games []library.Game) (map[string]Match, error) {
	if err := m.fetch(ctx); err != nil {
		return nil, err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	version, err := m.version()
	if err != nil {
		return nil, err
	}
	idx := m.readIndex()
	if idx.Manifest != version {
		idx = index{Manifest: version, Games: map[string]found{}}
	}
	matches := map[string]Match{}
	var unknown []library.Game
	for _, g := range games {
		if known, ok := idx.Games[g.ID]; ok && known.Exec == g.Exec {
			matches[g.ID] = known.Match
			continue
		}
		unknown = append(unknown, g)
	}
	if len(unknown) == 0 {
		return matches, nil
	}
	looked, err := m.lookUp(unknown)
	if err != nil {
		return nil, err
	}
	for _, g := range unknown {
		matches[g.ID] = looked[g.ID]
		idx.Games[g.ID] = found{Match: looked[g.ID], Exec: g.Exec}
	}
	return matches, m.writeIndex(idx)
}

func (m *Manager) lookUp(games []library.Game) (map[string]Match, error) {
	f, err := os.Open(m.manifest)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	choices := m.readChoices()
	found := map[string]Match{}
	var wants []Want
	for _, g := range games {
		switch chosen := choices[g.ID]; chosen {
		case choseNone:
		case "":
			wants = append(wants, GameOf(g).Want(g.ID, g.Name))
		default:
			if _, err := f.Seek(0, io.SeekStart); err != nil {
				return nil, err
			}
			// A name gone from the manifest leaves the game without paths, not the others without backups.
			entry, _ := Named(f, chosen)
			found[g.ID] = Match{Name: chosen, By: "choice", Entry: entry}
		}
	}
	if len(wants) == 0 {
		return found, nil
	}
	if _, err := f.Seek(0, io.SeekStart); err != nil {
		return nil, err
	}
	matches, err := Find(f, wants)
	maps.Copy(found, matches)
	return found, err
}

func (m *Manager) readIndex() index {
	idx := index{Games: map[string]found{}}
	if data, err := os.ReadFile(m.index); err == nil {
		_ = json.Unmarshal(data, &idx)
	}
	if idx.Games == nil {
		idx.Games = map[string]found{}
	}
	return idx
}

func (m *Manager) writeIndex(idx index) error {
	data, err := json.Marshal(idx)
	if err != nil {
		return err
	}
	return atomicfile.WriteFileMkdir(m.index, data, 0o600, 0o700)
}

func (m *Manager) readChoices() map[string]string {
	choices := map[string]string{}
	if data, err := os.ReadFile(m.choices); err == nil {
		_ = json.Unmarshal(data, &choices)
	}
	return choices
}
