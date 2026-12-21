package install

import (
	"cmp"
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"unicode"
)

const (
	maxDepth   = 5
	maxChoices = 12
	maxInfo    = 1 << 20
)

// Choice is one thing that may start the installed game.
type Choice struct {
	Name string `json:"name"`
	Exec string `json:"exec"`
	Args string `json:"args"`
	Dir  string `json:"dir"`
	Icon string `json:"icon,omitempty"`
}

// Programs lists the programs in a folder, to tell later which ones are new.
func Programs(dir string) []string {
	var found []string
	depth := strings.Count(filepath.Clean(dir), "/")
	_ = filepath.WalkDir(dir, func(path string, entry fs.DirEntry, err error) error {
		switch {
		case err != nil:
			return nil
		case entry.IsDir() && strings.Count(path, "/")-depth >= maxDepth:
			return filepath.SkipDir
		case entry.Type().IsRegular() && isProgram(path):
			found = append(found, path)
		}
		return nil
	})
	return found
}

// Find looks for the game in its folder and the new prefix, with the best guess first.
func Find(name, prefix, dir string, before []string) []Choice {
	old := map[string]bool{}
	for _, path := range before {
		old[path] = true
	}
	var programs []string
	for _, root := range append([]string{dir}, installRoots(prefix)...) {
		for _, path := range Programs(root) {
			if !old[path] {
				programs = append(programs, path)
			}
		}
	}

	choices := fromGOG(programs)
	choices = append(choices, fromShortcuts(prefix)...)
	slices.SortStableFunc(programs, func(a, b string) int { return cmp.Compare(rate(name, b), rate(name, a)) })
	for _, path := range programs {
		choices = append(choices, Choice{Name: strings.TrimSuffix(filepath.Base(path), filepath.Ext(path)), Exec: path, Dir: filepath.Dir(path)})
	}

	seen := map[string]bool{}
	choices = slices.DeleteFunc(choices, func(c Choice) bool {
		key := c.Exec + "\x00" + c.Args
		skip := seen[key] || isHelper(c.Exec) || isHelper(c.Name)
		seen[key] = true
		return skip
	})
	return choices[:min(len(choices), maxChoices)]
}

// installRoots are the folders of a new prefix that Windows did not come with.
func installRoots(prefix string) []string {
	var roots []string
	drive := filepath.Join(prefix, "drive_c")
	entries, _ := os.ReadDir(drive)
	for _, entry := range entries {
		switch lower := strings.ToLower(entry.Name()); {
		case !entry.IsDir() || lower == "windows" || lower == "users" || lower == "programdata":
		case strings.HasPrefix(lower, "program files"):
			vendors, _ := os.ReadDir(filepath.Join(drive, entry.Name()))
			for _, vendor := range vendors {
				if vendor.IsDir() && !isSystemFolder(vendor.Name()) {
					roots = append(roots, filepath.Join(drive, entry.Name(), vendor.Name()))
				}
			}
		default:
			roots = append(roots, filepath.Join(drive, entry.Name()))
		}
	}
	return roots
}

func isSystemFolder(name string) bool {
	switch strings.ToLower(name) {
	case "common files", "internet explorer", "windows media player", "windows nt":
		return true
	}
	return false
}

// fromGOG reads the file GOG puts next to its games, which names what starts them.
func fromGOG(programs []string) []Choice {
	var choices []Choice
	seen := map[string]bool{}
	for _, program := range programs {
		dir := filepath.Dir(program)
		if seen[dir] {
			continue
		}
		seen[dir] = true
		infos, _ := filepath.Glob(filepath.Join(escapeGlob(dir), "goggame-*.info"))
		for _, path := range infos {
			choices = append(choices, readGOG(dir, path)...)
		}
	}
	return choices
}

func readGOG(dir, path string) []Choice {
	stat, err := os.Stat(path)
	if err != nil || stat.Size() > maxInfo {
		return nil
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	var info struct {
		PlayTasks []struct {
			Primary   bool   `json:"isPrimary"`
			Hidden    bool   `json:"isHidden"`
			Type      string `json:"type"`
			Name      string `json:"name"`
			Path      string `json:"path"`
			Arguments string `json:"arguments"`
			Folder    string `json:"workingDir"`
		} `json:"playTasks"`
	}
	if json.Unmarshal(data, &info) != nil {
		return nil
	}
	var first, rest []Choice
	for _, task := range info.PlayTasks {
		exec, ok := below(dir, task.Path)
		if task.Hidden || task.Type != "FileTask" || !ok || !isProgram(exec) {
			continue
		}
		choice := Choice{Name: task.Name, Exec: exec, Args: quoteArgs(task.Arguments), Dir: filepath.Dir(exec)}
		if folder, ok := below(dir, task.Folder); ok && task.Folder != "" {
			choice.Dir = folder
		}
		if task.Primary {
			first = append(first, choice)
			continue
		}
		rest = append(rest, choice)
	}
	return append(first, rest...)
}

// below finds a relative Windows path without leaving dir.
func below(dir, path string) (string, bool) {
	at := dir
	for _, part := range strings.FieldsFunc(path, func(r rune) bool { return r == '\\' || r == '/' }) {
		if part == "." {
			continue
		}
		if part == ".." || strings.Contains(part, ":") {
			return "", false
		}
		if at = ignoreCase(at, part); at == "" {
			return "", false
		}
	}
	return at, true
}

func fromShortcuts(prefix string) []Choice {
	drive := filepath.Join(prefix, "drive_c")
	roots := []string{filepath.Join(drive, "ProgramData/Microsoft/Windows/Start Menu")}
	for _, pattern := range []string{"users/*/Desktop", "users/*/AppData/Roaming/Microsoft/Windows/Start Menu"} {
		matches, _ := filepath.Glob(filepath.Join(escapeGlob(drive), pattern))
		for _, match := range matches {
			// A link leads to the user's own desktop.
			if info, err := os.Lstat(match); err == nil && info.IsDir() {
				roots = append(roots, match)
			}
		}
	}
	var choices []Choice
	for _, root := range roots {
		_ = filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
			if err != nil || !entry.Type().IsRegular() || !strings.EqualFold(filepath.Ext(path), ".lnk") {
				return nil
			}
			link, ok := readShortcut(path)
			if !ok {
				return nil
			}
			exec, ok := toLinux(prefix, link.target)
			if !ok || !isProgram(exec) || inWindows(prefix, exec) {
				return nil
			}
			choice := Choice{Name: strings.TrimSuffix(entry.Name(), filepath.Ext(path)), Exec: exec, Args: quoteArgs(link.args), Dir: filepath.Dir(exec)}
			if dir, ok := toLinux(prefix, link.dir); ok {
				choice.Dir = dir
			}
			choices = append(choices, choice)
			return nil
		})
	}
	return choices
}

func inWindows(prefix, path string) bool {
	rel, err := filepath.Rel(filepath.Join(prefix, "drive_c"), path)
	return err == nil && strings.HasPrefix(strings.ToLower(rel), "windows/")
}

func isProgram(path string) bool {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".exe", ".bat", ".cmd":
		return true
	}
	return false
}

// isHelper knows what comes with games but does not start them.
func isHelper(path string) bool {
	name := strings.ToLower(filepath.Base(path))
	for _, word := range []string{"unins", "crash", "vcredist", "vc_redist", "dxsetup", "dxwebsetup", "dotnet", "oalinst", "physx", "redist", "notification_helper", "cefprocess", "subprocess", "quicksfv", "readme", "manual", "7z"} {
		if strings.Contains(name, word) {
			return true
		}
	}
	return false
}

func rate(name, path string) int {
	file, wanted := squash(strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))), squash(name)
	score := -10 * strings.Count(path, "/")
	switch {
	case file == wanted:
		score += 100
	case file != "" && (strings.Contains(wanted, file) || strings.Contains(file, wanted)):
		score += 60
	case strings.Contains(file, "launcher"):
		score += 20
	case strings.Contains(file, "config") || strings.Contains(file, "setup") || strings.Contains(file, "setting") || strings.Contains(file, "server") || strings.Contains(file, "editor"):
		score -= 50
	}
	return score
}

func squash(name string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			return unicode.ToLower(r)
		}
		return -1
	}, name)
}

// quoteArgs keeps the backslashes of Windows, which the library would read as escapes.
func quoteArgs(args string) string { return strings.ReplaceAll(strings.TrimSpace(args), `\`, `\\`) }

func escapeGlob(path string) string {
	return strings.NewReplacer(`\`, `\\`, `*`, `\*`, `?`, `\?`, `[`, `\[`).Replace(path)
}
