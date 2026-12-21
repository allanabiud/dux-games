// Package scan finds Linux native games in a folder and works out what starts each of them.
package scan

import (
	"bufio"
	"bytes"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"unicode"

	"github.com/allanabiud/dux-games/core/internal/library"
)

const (
	maxDepth        = 2
	maxAlternatives = 8
	ownLauncher     = 60
)

type Found struct {
	Name         string   `json:"name"`
	Dir          string   `json:"dir"`
	Exec         string   `json:"exec"`
	Icon         string   `json:"icon"`
	Alternatives []string `json:"alternatives"`
	Platform     string   `json:"platform,omitempty"`
	// Args and WorkDir belong to Exec, not to the alternatives.
	Args    string `json:"args,omitempty"`
	WorkDir string `json:"workDir,omitempty"`
	// Place is the folder or launcher data it was found in.
	Place string `json:"place"`
	// Source is the launcher it was found in, and Game everything that one knows about it.
	Source string        `json:"source,omitempty"`
	Game   *library.Game `json:"game,omitempty"`
}

type candidate struct {
	path  string
	score int
}

// Folder treats dir as one game when it holds a launcher itself, otherwise every folder in it is looked at.
func Folder(dir string) ([]Found, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	own := candidates(dir, 0)
	// Loose AppImages are separate games, not the launcher of the folder they lie in.
	if len(own) > 0 && own[0].score >= ownLauncher && !isAppImage(own[0].path) {
		return []Found{describe(dir, own)}, nil
	}
	found := []Found{}
	for _, entry := range entries {
		sub := filepath.Join(dir, entry.Name())
		info, err := os.Stat(sub)
		if err != nil || strings.HasPrefix(entry.Name(), ".") {
			continue
		}
		if !info.IsDir() {
			if isAppImage(entry.Name()) && kindOf(sub) == elf {
				found = append(found, Found{Name: prettify(stem(entry.Name())), Dir: dir, Exec: sub, Alternatives: []string{sub}})
			}
			continue
		}
		if list := candidates(sub, maxDepth); len(list) > 0 {
			found = append(found, describe(sub, list))
		}
	}
	return found, nil
}

func describe(dir string, list []candidate) Found {
	f := Found{Name: gameName(dir), Dir: dir, Exec: list[0].path, Icon: findIcon(dir)}
	for _, c := range list[:min(len(list), maxAlternatives)] {
		f.Alternatives = append(f.Alternatives, c.path)
	}
	return f
}

func candidates(root string, depth int) []candidate {
	var list []candidate
	_ = filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return fs.SkipDir
		}
		rel, _ := filepath.Rel(root, path)
		level := strings.Count(rel, string(filepath.Separator))
		if entry.IsDir() {
			if path != root && (level >= depth || skipDir(entry.Name())) {
				return fs.SkipDir
			}
			return nil
		}
		if score := rate(root, path, level); score > 0 {
			list = append(list, candidate{path, score})
		}
		return nil
	})
	slices.SortStableFunc(list, func(a, b candidate) int {
		if a.score != b.score {
			return b.score - a.score
		}
		return strings.Compare(a.path, b.path)
	})
	return list
}

func rate(root, path string, level int) int {
	name := strings.ToLower(filepath.Base(path))
	if skipFile(name) {
		return 0
	}
	var score int
	switch {
	case name == "start.sh" || name == "start.bash" || name == "start" || name == "run.sh" || name == "run" || name == "launch.sh":
		score = 100
	case squash(name) == squash(filepath.Base(root)):
		score = 90
	case isAppImage(name):
		score = 85
	case strings.HasSuffix(name, ".x86_64"):
		score = 80
	case strings.HasSuffix(name, ".x86"):
		score = 45
	case filepath.Ext(name) == "":
		score = 40
	case strings.HasSuffix(name, ".sh"):
		score = 20
	default:
		return 0
	}
	if kindOf(path) == other {
		return 0
	}
	return max(1, score-level*30)
}

func skipDir(name string) bool {
	lower := strings.ToLower(name)
	switch lower {
	case "docs", "support", "lib", "lib32", "lib64", "libs", "backups", "mods", "node_modules", "locales", "content", "assets":
		return true
	}
	return strings.HasPrefix(lower, ".") || strings.HasSuffix(lower, "_data")
}

func skipFile(name string) bool {
	for _, word := range []string{"uninstall", "install", "setup", "server", "crash", "sandbox", "xdg-", "desktop", "open-folder", "mono"} {
		if strings.Contains(name, word) {
			return true
		}
	}
	return strings.Contains(name, ".so")
}

type kind int

const (
	other kind = iota
	elf
	script
)

func kindOf(path string) kind {
	info, err := os.Stat(path)
	if err != nil || !info.Mode().IsRegular() {
		return other
	}
	f, err := os.Open(path)
	if err != nil {
		return other
	}
	defer f.Close()
	head := make([]byte, 4)
	n, _ := io.ReadFull(f, head)
	switch {
	case bytes.Equal(head[:n], []byte("\x7fELF")):
		return elf
	case bytes.HasPrefix(head[:n], []byte("#!")):
		return script
	}
	return other
}

func isAppImage(name string) bool { return strings.EqualFold(filepath.Ext(name), ".appimage") }

func stem(name string) string { return strings.TrimSuffix(name, filepath.Ext(name)) }

// GOG installers leave the title on the first line of gameinfo.
func gameName(dir string) string {
	f, err := os.Open(filepath.Join(dir, "gameinfo"))
	if err != nil {
		return prettify(filepath.Base(dir))
	}
	defer f.Close()
	line, _ := bufio.NewReader(io.LimitReader(f, 256)).ReadString('\n')
	if line = strings.TrimSpace(line); line != "" {
		return line
	}
	return prettify(filepath.Base(dir))
}

func prettify(name string) string {
	words := strings.FieldsFunc(name, func(r rune) bool { return r == '-' || r == '_' || unicode.IsSpace(r) })
	for i, word := range words {
		runes := []rune(word)
		runes[0] = unicode.ToUpper(runes[0])
		words[i] = string(runes)
	}
	if len(words) == 0 {
		return name
	}
	return strings.Join(words, " ")
}

func squash(name string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			return unicode.ToLower(r)
		}
		return -1
	}, name)
}

func findIcon(dir string) string {
	for _, name := range []string{"support/icon.png", "icon.png", "game/icon.png", "icon.bmp"} {
		if path := filepath.Join(dir, name); isFile(path) {
			return path
		}
	}
	for _, pattern := range []string{"*_Data/Resources/UnityPlayer.png", "game/*_Data/Resources/UnityPlayer.png", "*.png", "*.bmp"} {
		if matches, _ := filepath.Glob(filepath.Join(escapeGlob(dir), pattern)); len(matches) > 0 {
			return matches[0]
		}
	}
	return ""
}

func escapeGlob(path string) string {
	return strings.NewReplacer(`\`, `\\`, `*`, `\*`, `?`, `\?`, `[`, `\[`).Replace(path)
}

func isFile(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.Mode().IsRegular()
}
