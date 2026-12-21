package install

import (
	"bufio"
	"bytes"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/allanabiud/dux-games/core/internal/library"
	"github.com/allanabiud/dux-games/core/internal/scan"
)

var (
	ErrNotExecutable = errors.New("the installer is not marked as executable")
	errNoTerminal    = errors.New("this installer needs a terminal, such as Alacritty, kitty, foot or Konsole")

	makeselfLabel = regexp.MustCompile(`(?m)^label="([^"\n]+)"`)
)

// inspectLinux has nothing to go by but the first bytes, as these files are called anything.
func inspectLinux(path string) (Info, error) {
	file, err := os.Open(path)
	if err != nil {
		return Info{}, err
	}
	defer file.Close()
	head, _ := io.ReadAll(io.LimitReader(file, 64<<10))
	switch {
	case bytes.HasPrefix(head, []byte("\x7fELF")) && len(head) > 10 && string(head[8:10]) == "AI", strings.EqualFold(filepath.Ext(path), ".appimage"):
		return Info{}, errors.New("an AppImage needs no installing, add it as a Linux game")
	case bytes.HasPrefix(head, []byte("\x7fELF")), bytes.HasPrefix(head, []byte("#!")):
	default:
		return Info{}, errors.New("this is not an installer that can be run")
	}
	if info, ok := inspectGOG(path); ok {
		return info, nil
	}
	info := Info{Name: nameFromFile(path), Kind: Script}
	if label := makeselfLabel.FindSubmatch(head); label != nil {
		info.Name = strings.TrimSpace(string(label[1]))
	}
	return info, nil
}

// linuxCommand opens the installer in a terminal, since many ask their questions there. The others open a window of
// their own from it.
func linuxCommand(path string) ([]string, error) {
	command := []string{path}
	info, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	interpreter := shebang(path)
	if info.Mode()&0o111 == 0 {
		if len(interpreter) == 0 {
			return nil, ErrNotExecutable
		}
		command = append(interpreter, path)
	}
	terminal := terminal()
	if len(terminal) == 0 && len(interpreter) > 0 {
		return nil, errNoTerminal
	}
	return append(terminal, command...), nil
}

func shebang(path string) []string {
	file, err := os.Open(path)
	if err != nil {
		return nil
	}
	defer file.Close()
	line, _ := bufio.NewReader(io.LimitReader(file, 256)).ReadString('\n')
	if !strings.HasPrefix(line, "#!") {
		return nil
	}
	return strings.Fields(line[2:])
}

// terminal leaves out those that hand over to a process of their own, which nobody could wait for.
func terminal() []string {
	for _, name := range []string{os.Getenv("TERMINAL"), "alacritty", "kitty", "foot", "ghostty", "konsole", "xterm"} {
		switch filepath.Base(name) {
		case "alacritty", "kitty", "foot", "ghostty", "konsole", "xterm":
		default:
			continue
		}
		if path, err := exec.LookPath(name); err == nil {
			return []string{path, "-e"}
		}
	}
	return nil
}

// MenuEntries are the user's own entries in the menu of the desktop, to tell later which ones are new.
func MenuEntries() []string {
	home, _ := os.UserHomeDir()
	data := os.Getenv("XDG_DATA_HOME")
	if data == "" {
		data = filepath.Join(home, ".local/share")
	}
	entries, _ := filepath.Glob(filepath.Join(escapeGlob(data), "applications/*.desktop"))
	return entries
}

// FindLinux looks in the folder first, and where new menu entries lead for games that went elsewhere.
func FindLinux(dir string, before []string) []Choice {
	choices := scanFolder(dir)
	for _, entry := range MenuEntries() {
		if len(choices) > 0 {
			break
		}
		if exec := entryProgram(entry); exec != "" && !slices.Contains(before, entry) {
			choices = scanFolder(filepath.Dir(exec))
		}
	}
	return choices[:min(len(choices), maxChoices)]
}

func scanFolder(dir string) []Choice {
	found, _ := scan.Folder(dir)
	var choices []Choice
	for _, game := range found {
		for _, exec := range game.Alternatives {
			label, err := filepath.Rel(dir, exec)
			if err != nil {
				label = filepath.Base(exec)
			}
			choices = append(choices, Choice{Name: label, Exec: exec, Dir: filepath.Dir(exec), Icon: game.Icon})
		}
	}
	return choices
}

func entryProgram(path string) string {
	data, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	for _, line := range strings.Split(string(data), "\n") {
		command, ok := strings.CutPrefix(line, "Exec=")
		if !ok {
			continue
		}
		args, err := library.SplitArgs(command)
		if err == nil && len(args) > 0 && filepath.IsAbs(args[0]) && filepath.Dir(args[0]) != "/usr/bin" {
			return args[0]
		}
	}
	return ""
}
