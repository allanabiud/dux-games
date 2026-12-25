package saves

import (
	"io/fs"
	"maps"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/allanabiud/dux-games/core/internal/library"
)

const (
	tagSave   = "save"
	tagConfig = "config"
	// How far above the game's program GOG's info file is looked for.
	gogLevels = 3
)

// Game is where a game of the library is, as far as its saves go.
type Game struct {
	Windows bool
	// Base is the game's own folder, which <base> stands for.
	Base   string
	Prefix string
	GOG    []string
}

// GameOf finds a game's folder: the one GOG's info file is in, or else the one it starts in.
func GameOf(g library.Game) Game {
	game := Game{Windows: g.Platform == library.Windows, Prefix: g.Prefix, Base: g.Dir}
	if game.Base == "" && g.Exec != "" {
		game.Base = filepath.Dir(g.Exec)
	}
	for dir, level := filepath.Dir(g.Exec), 0; g.Exec != "" && level < gogLevels; dir, level = filepath.Dir(dir), level+1 {
		infos, _ := filepath.Glob(filepath.Join(escape(dir), "goggame-*.info"))
		for _, info := range infos {
			number := strings.TrimSuffix(strings.TrimPrefix(filepath.Base(info), "goggame-"), ".info")
			game.GOG = append(game.GOG, number)
		}
		if len(infos) > 0 {
			game.Base = dir
			break
		}
	}
	return game
}

// Want is what the game is looked for by in the manifest.
func (g Game) Want(id, name string) Want {
	want := Want{ID: id, Title: Plain(name), GOG: g.GOG}
	if g.Base != "" {
		want.Folders = []string{strings.ToLower(filepath.Base(g.Base)), strings.ToLower(filepath.Base(filepath.Dir(g.Base)))}
	}
	return want
}

// Places are the folders the manifest's placeholders stand for. A Windows game's are in its prefix, and it has none
// until the prefix is made.
func (g Game) Places(home, user string) map[string]string {
	places := map[string]string{}
	if g.Base != "" {
		places["<base>"] = g.Base
		places["<root>"] = filepath.Dir(g.Base)
		places["<game>"] = filepath.Base(g.Base)
	}
	if !g.Windows {
		places["<home>"] = home
		places["<xdgData>"] = xdg("XDG_DATA_HOME", filepath.Join(home, ".local", "share"))
		places["<xdgConfig>"] = xdg("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
		places["<osUserName>"] = user
		return places
	}
	drive := filepath.Join(g.Prefix, "drive_c")
	users := filepath.Join(drive, "users")
	name := prefixUser(users, user)
	if g.Prefix == "" || name == "" {
		return places
	}
	profile := filepath.Join(users, name)
	documents := filepath.Join(profile, "Documents")
	if _, err := os.Stat(documents); err != nil {
		if old := filepath.Join(profile, "My Documents"); exists(old) {
			documents = old
		}
	}
	places["<home>"] = profile
	places["<osUserName>"] = name
	places["<winAppData>"] = filepath.Join(profile, "AppData", "Roaming")
	places["<winLocalAppData>"] = filepath.Join(profile, "AppData", "Local")
	places["<winLocalAppDataLow>"] = filepath.Join(profile, "AppData", "LocalLow")
	places["<winDocuments>"] = documents
	places["<winPublic>"] = filepath.Join(users, "Public")
	places["<winProgramData>"] = filepath.Join(drive, "ProgramData")
	places["<winDir>"] = filepath.Join(drive, "windows")
	return places
}

// prefixUser is the profile Wine made: Proton names it steamuser, plain Wine after the user.
func prefixUser(users, user string) string {
	for _, name := range []string{"steamuser", user} {
		if name != "" && exists(filepath.Join(users, name)) {
			return name
		}
	}
	entries, _ := os.ReadDir(users)
	for _, entry := range entries {
		if entry.IsDir() && entry.Name() != "Public" {
			return entry.Name()
		}
	}
	return ""
}

func xdg(key, fallback string) string {
	if dir := os.Getenv(key); filepath.IsAbs(dir) {
		return dir
	}
	return fallback
}

func exists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

// File is a file of a game's saves, by where it is and by the placeholder path that stays the same across prefixes.
type File struct {
	Logical string `json:"path"`
	Path    string `json:"-"`
	Size    int64  `json:"size"`
}

// Applies is whether a rule is for this kind of game: Linux or Windows, and from no store or one it has.
func (g Game) Applies(rule Rule) bool {
	if !slices.ContainsFunc(rule.Tags, func(tag string) bool { return tag == tagSave || tag == tagConfig }) {
		return false
	}
	if len(rule.When) == 0 {
		return true
	}
	os := "linux"
	if g.Windows {
		os = "windows"
	}
	return slices.ContainsFunc(rule.When, func(w When) bool {
		return (w.OS == "" || w.OS == os) && (w.Store == "" || w.Store == "gog" && len(g.GOG) > 0)
	})
}

// Covered is whether any of the entry's paths are for this kind of game, and start from a folder it has.
func (g Game) Covered(entry Entry) bool {
	for pattern, rule := range entry.Files {
		start, ok := leading(pattern)
		if ok && g.Applies(rule) && g.has(start) {
			return true
		}
	}
	return false
}

func (g Game) has(placeholder string) bool {
	switch placeholder {
	case "<base>", "<root>", "<game>", "<home>":
		return true
	case "<xdgData>", "<xdgConfig>":
		return !g.Windows
	}
	return g.Windows && strings.HasPrefix(placeholder, "<win")
}

// Logical writes a folder from the place it is in, the closest one, so it still holds when the place moves.
func Logical(folder string, places map[string]string) (string, error) {
	folder = filepath.Clean(folder)
	best, bestRoot := "", ""
	for _, key := range slices.Sorted(maps.Keys(places)) {
		root := places[key]
		if root == "" || len(root) <= len(bestRoot) {
			continue
		}
		rel, err := filepath.Rel(root, folder)
		if err != nil || !filepath.IsLocal(rel) && rel != "." {
			continue
		}
		best, bestRoot = key, root
	}
	if best == "" {
		return "", ErrOutside
	}
	rel, _ := filepath.Rel(bestRoot, folder)
	if rel == "." && best == "<home>" {
		return "", ErrWholeHome
	}
	return path.Join(best, filepath.ToSlash(rel)), nil
}

var placeholder = regexp.MustCompile(`<[A-Za-z]+>`)

// Files lists what the entry's paths hold for this game now.
func (g Game) Files(entry Entry, places map[string]string) []File {
	seen := map[string]bool{}
	var files []File
	for pattern, rule := range entry.Files {
		if !g.Applies(rule) {
			continue
		}
		start, ok := leading(pattern)
		root := places[start]
		if !ok || root == "" {
			continue
		}
		resolved, ok := substitute(pattern, places)
		if !ok {
			continue
		}
		for _, match := range expand(resolved) {
			collect(match, func(path string, size int64) {
				if seen[path] {
					return
				}
				rel, err := filepath.Rel(root, path)
				if err != nil || !filepath.IsLocal(rel) && rel != "." {
					return
				}
				seen[path] = true
				files = append(files, File{Logical: filepath.ToSlash(filepath.Join(start, rel)), Path: path, Size: size})
			})
		}
	}
	slices.SortFunc(files, func(a, b File) int { return strings.Compare(a.Logical, b.Logical) })
	return files
}

// Place is a folder looked in for saves, and what it holds.
type Place struct {
	Path   string `json:"path"`
	Files  int    `json:"files"`
	Bytes  int64  `json:"bytes"`
	Exists bool   `json:"exists"`
}

// Where lists the folders the entry's paths are in, each once, with the files found in it.
func (g Game) Where(entry Entry, places map[string]string, files []File) []Place {
	seen := map[string]bool{}
	where := []Place{}
	for pattern, rule := range entry.Files {
		if !g.Applies(rule) {
			continue
		}
		start, ok := leading(pattern)
		if !ok || places[start] == "" {
			continue
		}
		resolved, ok := substitute(pattern, places)
		if !ok {
			continue
		}
		dir := folderOf(resolved)
		if seen[dir] {
			continue
		}
		seen[dir] = true
		place := Place{Path: dir, Exists: exists(dir)}
		for _, f := range files {
			if rel, err := filepath.Rel(dir, f.Path); err == nil && filepath.IsLocal(rel) {
				place.Files++
				place.Bytes += f.Size
			}
		}
		where = append(where, place)
	}
	slices.SortFunc(where, func(a, b Place) int { return strings.Compare(a.Path, b.Path) })
	return where
}

// folderOf is the folder a pattern is in: the part before any wildcard, or the folder of a single file.
func folderOf(pattern string) string {
	var plain strings.Builder
	for i := 0; i < len(pattern); i++ {
		switch c := pattern[i]; c {
		case '\\':
			if i+1 < len(pattern) {
				i++
				plain.WriteByte(pattern[i])
			}
			continue
		case '*', '?', '[':
			return filepath.Dir(plain.String() + "x")
		default:
			plain.WriteByte(c)
		}
	}
	dir := plain.String()
	if info, err := os.Stat(dir); err == nil && info.IsDir() {
		return dir
	}
	return filepath.Dir(dir)
}

// leading is the placeholder a path starts from, which its files are kept relative to.
func leading(pattern string) (string, bool) {
	start := placeholder.FindStringIndex(pattern)
	if start == nil || start[0] != 0 {
		return "", false
	}
	return pattern[:start[1]], true
}

func substitute(pattern string, places map[string]string) (string, bool) {
	ok := true
	resolved := placeholder.ReplaceAllStringFunc(pattern, func(key string) string {
		switch key {
		case "<storeUserId>", "<storeGameId>":
			return "*"
		}
		value, known := places[key]
		if !known {
			ok = false
		}
		return escape(value)
	})
	return filepath.Clean(resolved), ok
}

func escape(path string) string {
	return strings.NewReplacer(`\`, `\\`, "*", `\*`, "?", `\?`, "[", `\[`).Replace(path)
}

// expand finds what a pattern names. ** goes through folders at any depth, which Glob cannot.
func expand(pattern string) []string {
	if !strings.Contains(pattern, "**") {
		matches, _ := filepath.Glob(pattern)
		return matches
	}
	head, _, _ := strings.Cut(pattern, "**")
	roots, _ := filepath.Glob(strings.TrimSuffix(head, "/"))
	matcher := regexp.MustCompile("^" + globRegexp(pattern) + "$")
	var found []string
	for _, root := range roots {
		_ = filepath.WalkDir(root, func(path string, _ fs.DirEntry, err error) error {
			if err == nil && matcher.MatchString(path) {
				found = append(found, path)
			}
			return nil
		})
	}
	return found
}

func globRegexp(pattern string) string {
	var out strings.Builder
	for i := 0; i < len(pattern); i++ {
		switch c := pattern[i]; {
		case strings.HasPrefix(pattern[i:], "**/"):
			out.WriteString("(?:.*/)?")
			i += 2
		case strings.HasPrefix(pattern[i:], "**"):
			out.WriteString(".*")
			i++
		case c == '*':
			out.WriteString("[^/]*")
		case c == '?':
			out.WriteString("[^/]")
		case c == '\\' && i+1 < len(pattern):
			i++
			out.WriteString(regexp.QuoteMeta(string(pattern[i])))
		default:
			out.WriteString(regexp.QuoteMeta(string(c)))
		}
	}
	return out.String()
}

// collect visits the files at path: the file itself, or each one in the folder.
func collect(path string, visit func(path string, size int64)) {
	_ = filepath.WalkDir(path, func(p string, entry fs.DirEntry, err error) error {
		if err != nil || !entry.Type().IsRegular() {
			return nil
		}
		if info, err := entry.Info(); err == nil {
			visit(p, info.Size())
		}
		return nil
	})
}
