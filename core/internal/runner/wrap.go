package runner

import (
	"fmt"
	"os/exec"
	"slices"

	"github.com/allanabiud/dux-games/core/internal/library"
)

var toolCommands = map[string]string{
	library.GameMode:  "gamemoderun",
	library.Gamescope: "gamescope",
	library.MangoHud:  "mangohud",
}

// Installed tells which of the tools a game can be started with are there.
func Installed() map[string]bool {
	found := map[string]bool{}
	for tool, command := range toolCommands {
		_, err := exec.LookPath(command)
		found[tool] = err == nil
	}
	return found
}

// Wrap is what goes in front of everything else that starts the game.
func Wrap(g library.Game) ([]string, error) {
	var wrap []string
	uses := func(tool string) bool { return slices.Contains(g.Tools, tool) }
	for _, tool := range g.Tools {
		if _, err := exec.LookPath(toolCommands[tool]); err != nil {
			return nil, fmt.Errorf("%s is not installed, turn it off for %s or install it", toolCommands[tool], g.Name)
		}
	}
	if uses(library.GameMode) {
		wrap = append(wrap, toolCommands[library.GameMode])
	}
	if uses(library.Gamescope) {
		args, err := library.SplitArgs(g.Gamescope)
		if err != nil {
			return nil, err
		}
		wrap = append(append(wrap, toolCommands[library.Gamescope]), args...)
		// Inside of gamescope, MangoHud has to be drawn by it.
		if uses(library.MangoHud) {
			wrap = append(wrap, "--mangoapp")
		}
		wrap = append(wrap, "--")
	}
	own, err := library.SplitArgs(g.Wrapper)
	if err != nil {
		return nil, err
	}
	wrap = append(wrap, own...)
	if uses(library.MangoHud) && !uses(library.Gamescope) {
		wrap = append(wrap, toolCommands[library.MangoHud])
	}
	return wrap, nil
}
