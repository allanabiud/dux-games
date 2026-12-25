// Package saves finds where games keep their saves, by Ludusavi's manifest of PCGamingWiki's save locations, and
// backs them up and puts them back.
package saves

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"

	"go.yaml.in/yaml/v3"

	"github.com/duxlabs-dev/dux-go/atomicfile"
)

const (
	ManifestURL = "https://raw.githubusercontent.com/mtkennerly/ludusavi-manifest/refs/heads/data/data/manifest.yaml"
	// The manifest is close to 20 MB, and checked for a newer one at most this often.
	manifestAge  = 7 * 24 * time.Hour
	manifestMax  = 128 << 20
	longestLine  = 1 << 20
	matchByGOG   = "gog"
	matchByDir   = "folder"
	matchByTitle = "name"
)

// Entry is a game of the manifest, with what is needed here.
type Entry struct {
	Files    map[string]Rule `yaml:"files" json:"files,omitempty"`
	Registry map[string]any  `yaml:"registry" json:"-"`
}

// Rule says when a path holds data of the game, and what kind.
type Rule struct {
	Tags []string `yaml:"tags" json:"tags,omitempty"`
	When []When   `yaml:"when" json:"when,omitempty"`
}

type When struct {
	OS    string `yaml:"os" json:"os,omitempty"`
	Store string `yaml:"store" json:"store,omitempty"`
}

// Want is what a game of the library can be found by in the manifest.
type Want struct {
	ID    string
	Title string
	GOG   []string
	// Folders are the names of the game's folder and the one above, as the manifest knows installs by those.
	Folders []string
}

// Match is the manifest's entry for a game, and how it was found.
type Match struct {
	Name  string `json:"name"`
	By    string `json:"by"`
	Entry Entry  `json:"entry"`
}

// Update fetches the manifest when the copy at path is missing or old, and reports whether it changed.
func Update(ctx context.Context, client *http.Client, url, path string) (bool, error) {
	if Fresh(path) {
		return false, nil
	}
	info, _ := os.Stat(path)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return false, err
	}
	tag, _ := os.ReadFile(path + ".etag")
	if len(tag) > 0 && info != nil {
		req.Header.Set("If-None-Match", string(tag))
	}
	resp, err := client.Do(req)
	if err != nil {
		return false, err
	}
	defer resp.Body.Close()
	switch resp.StatusCode {
	case http.StatusNotModified:
		now := time.Now()
		return false, os.Chtimes(path, now, now)
	case http.StatusOK:
	default:
		return false, fmt.Errorf("the list of save locations could not be downloaded: %s", resp.Status)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, manifestMax+1))
	if err != nil {
		return false, err
	}
	if len(data) > manifestMax {
		return false, errors.New("the list of save locations is larger than expected")
	}
	if err := atomicfile.WriteFileMkdir(path, data, 0o644, 0o755); err != nil {
		return false, err
	}
	return true, atomicfile.WriteFileMkdir(path+".etag", []byte(resp.Header.Get("ETag")), 0o644, 0o755)
}

// Fresh is whether the copy at path was checked within the last week.
func Fresh(path string) bool {
	info, err := os.Stat(path)
	return err == nil && time.Since(info.ModTime()) < manifestAge
}

// block is one game of the manifest as text, with the few fields that find it.
type block struct {
	name    string
	text    []byte
	gog     string
	folders []string
}

// scan goes through the manifest a game at a time, so that it never has to be held whole. The block it visits is
// only good until visit returns, as its text is reused for the next one.
func scan(r io.Reader, visit func(b *block) bool) error {
	lines := bufio.NewScanner(r)
	lines.Buffer(make([]byte, 64<<10), longestLine)
	current := &block{text: make([]byte, 0, 64<<10)}
	started := false
	section := ""
	for lines.Scan() {
		line := lines.Bytes()
		switch {
		case len(line) == 0 || line[0] == '#' || bytes.Equal(line, []byte("---")):
			continue
		case line[0] != ' ':
			if started && !visit(current) {
				return nil
			}
			started = true
			current.name = unquote(string(bytes.TrimSuffix(line, []byte(":"))))
			current.text, current.gog, current.folders = current.text[:0], "", current.folders[:0]
			section = ""
		case !started:
			continue
		case bytes.HasPrefix(line, []byte("    ")) && !bytes.HasPrefix(line, []byte("     ")):
			field := bytes.TrimSpace(line)
			switch section {
			case "gog":
				if id, ok := bytes.CutPrefix(field, []byte("id: ")); ok {
					current.gog = string(id)
				}
			case "installDir":
				key, _, _ := bytes.Cut(field, []byte(": "))
				current.folders = append(current.folders, unquote(string(bytes.TrimSuffix(key, []byte(":")))))
			}
		case bytes.HasPrefix(line, []byte("  ")) && !bytes.HasPrefix(line, []byte("   ")):
			section = string(bytes.TrimSuffix(bytes.TrimSpace(line), []byte(":")))
		}
		current.text = append(current.text, line...)
		current.text = append(current.text, '\n')
	}
	if started {
		visit(current)
	}
	return lines.Err()
}

func unquote(key string) string {
	switch {
	case strings.HasPrefix(key, `"`):
		if plain, err := strconv.Unquote(key); err == nil {
			return plain
		}
	case strings.HasPrefix(key, "'") && strings.HasSuffix(key, "'") && len(key) > 1:
		return strings.ReplaceAll(key[1:len(key)-1], "''", "'")
	}
	return key
}

// Find looks for the games in the manifest: by GOG's number first, then by the name of their folder, then by title.
func Find(r io.Reader, wants []Want) (map[string]Match, error) {
	rank := map[string]int{matchByGOG: 3, matchByDir: 2, matchByTitle: 1}
	found := map[string]Match{}
	err := scan(r, func(b *block) bool {
		title := Plain(b.name)
		for _, want := range wants {
			by := ""
			switch {
			case b.gog != "" && slices.Contains(want.GOG, b.gog):
				by = matchByGOG
			case slices.ContainsFunc(b.folders, func(folder string) bool { return slices.Contains(want.Folders, strings.ToLower(folder)) }):
				by = matchByDir
			case title != "" && title == want.Title:
				by = matchByTitle
			default:
				continue
			}
			if rank[by] <= rank[found[want.ID].By] {
				continue
			}
			entry, err := parse(b)
			if err != nil || len(entry.Files) == 0 && len(entry.Registry) == 0 {
				continue
			}
			found[want.ID] = Match{Name: b.name, By: by, Entry: entry}
		}
		return true
	})
	return found, err
}

// Named reads one game of the manifest, which the user chose by its name.
func Named(r io.Reader, name string) (Entry, error) {
	var entry Entry
	err := errors.New("the game is not in the list of save locations")
	scanErr := scan(r, func(b *block) bool {
		if b.name != name {
			return true
		}
		entry, err = parse(b)
		return false
	})
	if scanErr != nil {
		return Entry{}, scanErr
	}
	return entry, err
}

// Search lists the games of the manifest whose title has the words in it, the closest first.
func Search(r io.Reader, query string, limit int) ([]string, error) {
	words := strings.Fields(strings.ToLower(query))
	if len(words) == 0 {
		return nil, nil
	}
	var names []string
	err := scan(r, func(b *block) bool {
		lower := strings.ToLower(b.name)
		if !bytes.Contains(b.text, []byte("\n  files:\n")) {
			return true
		}
		for _, word := range words {
			if !strings.Contains(lower, word) {
				return true
			}
		}
		names = append(names, b.name)
		return true
	})
	slices.SortStableFunc(names, func(a, b string) int { return len(a) - len(b) })
	return names[:min(len(names), limit)], err
}

func parse(b *block) (Entry, error) {
	var doc map[string]Entry
	if err := yaml.Unmarshal(b.text, &doc); err != nil {
		return Entry{}, err
	}
	for _, entry := range doc {
		return entry, nil
	}
	return Entry{}, errors.New("the entry is empty")
}

// Plain is a title without case, spaces and signs, which finds it however it is written.
func Plain(title string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			return unicode.ToLower(r)
		}
		return -1
	}, title)
}

// ManifestPath is where the manifest is kept in the cache.
func ManifestPath(cacheDir string) string {
	return filepath.Join(cacheDir, "save-locations.yaml")
}
