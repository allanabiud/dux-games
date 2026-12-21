package compat

import (
	"bufio"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/allanabiud/dux-games/core/internal/library"
)

const (
	winetricks    = "winetricks"
	settingKind   = "settings"
	longestScript = 1 << 20
	longestTitle  = 90
)

var (
	ErrNoWinetricks  = errors.New("install winetricks to add components with Wine")
	ErrRunnerHasNone = errors.New("this Proton build comes without winetricks, choose GE-Proton or UMU-Proton")
	ErrNothingToAdd  = errors.New("everything chosen is installed already")
	componentName    = regexp.MustCompile(`^[a-zA-Z0-9_][a-zA-Z0-9_-]*(=[a-zA-Z0-9]*)?$`)
	componentKinds   = []string{"dlls", "fonts", settingKind}
	usuallyAsked     = []string{"vcrun2022", "d3dx9", "d3dcompiler_47", "d3dcompiler_43", "corefonts", "dotnet48", "dotnet40", "xact", "xna40", "physx"}
	dllListInParens  = regexp.MustCompile(`\s*\([^)]*\.dll[^)]*\)`)
)

// Component is something winetricks can put into a prefix or change in it.
type Component struct {
	Name  string `json:"name"`
	Title string `json:"title"`
	Kind  string `json:"kind"`
	// Common is set for what games ask for the most.
	Common    bool `json:"common"`
	Installed bool `json:"installed"`
}

func (f *Finder) runnerOf(g library.Game) string {
	if g.Runner != "" {
		return g.Runner
	}
	return f.Default(f.List())
}

// script is the system's winetricks for Wine. Proton only works with its own.
func (f *Finder) script(g library.Game) (string, error) {
	runner := f.runnerOf(g)
	switch {
	case runner == "":
		return "", ErrNoRunner
	case IsWine(runner):
		path, err := exec.LookPath(winetricks)
		if err != nil {
			return "", ErrNoWinetricks
		}
		return path, nil
	}
	path := filepath.Join(runner, "protonfixes", winetricks)
	if _, err := os.Stat(path); err != nil {
		return "", ErrRunnerHasNone
	}
	return path, nil
}

// Components lists what winetricks offers for a game, with what is asked for the most first.
func (f *Finder) Components(g library.Game) ([]Component, error) {
	path, err := f.script(g)
	if err != nil {
		return nil, err
	}
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()

	data, _ := os.ReadFile(filepath.Join(g.Prefix, "winetricks.log"))
	installed := strings.Fields(string(data))
	list := []Component{}
	open := false
	lines := bufio.NewScanner(file)
	lines.Buffer(nil, longestScript)
	for lines.Scan() {
		line := strings.TrimSpace(lines.Text())
		if rest, ok := strings.CutPrefix(line, "w_metadata "); ok {
			fields := strings.Fields(rest)
			open = len(fields) > 1 && componentName.MatchString(fields[0]) && slices.Contains(componentKinds, fields[1])
			if open {
				list = append(list, Component{Name: fields[0], Kind: fields[1], Common: slices.Contains(usuallyAsked, fields[0]), Installed: fields[1] != settingKind && slices.Contains(installed, fields[0])})
			}
		}
		if title, ok := strings.CutPrefix(line, "title="); ok && open {
			list[len(list)-1].Title = plainComponentTitle(title)
		}
		open = open && strings.HasSuffix(line, `\`)
	}
	slices.SortStableFunc(list, func(a, b Component) int { return askedPlace(a) - askedPlace(b) })
	return list, lines.Err()
}

func askedPlace(c Component) int {
	if i := slices.Index(usuallyAsked, c.Name); i >= 0 {
		return i
	}
	return len(usuallyAsked) + slices.Index(componentKinds, c.Kind)
}

func plainComponentTitle(title string) string {
	title = strings.Trim(strings.TrimSpace(strings.TrimSuffix(title, `\`)), `"'`)
	title = dllListInParens.ReplaceAllString(title, "")
	if strings.Contains(title, "$") {
		return ""
	}
	if runes := []rune(title); len(runes) > longestTitle {
		return string(runes[:longestTitle]) + "…"
	}
	return title
}

// AddComponents changes what Prepare worked out for the game into the call of winetricks, and tells what is left to add.
func (f *Finder) AddComponents(g library.Game, launch *Launch, names []string) ([]string, error) {
	path, err := f.script(g)
	if err != nil {
		return nil, err
	}
	offered, err := f.Components(g)
	if err != nil {
		return nil, err
	}
	// umu gives up on all of them when one is there already.
	var wanted []string
	for _, name := range names {
		i := slices.IndexFunc(offered, func(c Component) bool { return c.Name == name })
		if i < 0 {
			return nil, errors.New("winetricks does not know " + name)
		}
		if !offered[i].Installed {
			wanted = append(wanted, name)
		}
	}
	if len(wanted) == 0 {
		return nil, ErrNothingToAdd
	}
	launch.Env["WINETRICKS_LATEST_VERSION_CHECK"] = "disabled"
	if IsWine(launch.Runner) {
		// The other downloaders write their progress in ways of their own.
		if _, err := exec.LookPath("curl"); err == nil {
			launch.Env["WINETRICKS_DOWNLOADER"] = "curl"
		}
		launch.Command = append([]string{path, "-q"}, wanted...)
		return wanted, nil
	}
	launch.Command = append(slices.Clone(launch.Command), append([]string{winetricks}, wanted...)...)
	return wanted, nil
}
