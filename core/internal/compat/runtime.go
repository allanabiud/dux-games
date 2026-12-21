package compat

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/allanabiud/dux-games/core/internal/library"
)

// steamRuntime is the runtime that Steam starts native games in, and where umu keeps it.
const (
	steamRuntime       = "umu-sniper"
	steamRuntimeFolder = "steamrt3"
)

// InRuntime starts a Linux game through umu, in Steam's runtime, for games that miss libraries on the system.
func (m *Manager) InRuntime(ctx context.Context, g library.Game) (Launch, error) {
	umu, err := m.getUmu(ctx)
	if err != nil {
		return Launch{}, err
	}
	env := map[string]string{
		"UMU_NO_PROTON":      "1",
		"PROTONPATH":         steamRuntime,
		"GAMEID":             defaultFixes,
		"UMU_RUNTIME_UPDATE": "0",
		// The container sees the home folder, but a game may be on another drive.
		"PRESSURE_VESSEL_FILESYSTEMS_RW": strings.Trim(os.Getenv("PRESSURE_VESSEL_FILESYSTEMS_RW")+":"+filepath.Dir(g.Exec), ":"),
	}
	maps.Copy(env, g.Env)
	return Launch{Command: []string{umu}, Runner: steamRuntime, New: !isDir(runtimeDir()), Env: env}, nil
}

// getUmu downloads umu when neither the system nor an earlier download has it.
func (m *Manager) getUmu(ctx context.Context) (string, error) {
	umu, err := m.umu()
	if !errors.Is(err, ErrNoUmu) {
		return umu, err
	}
	if _, err := exec.LookPath("python3"); err != nil {
		return "", ErrNoPython
	}
	ctx, cancel := context.WithTimeout(ctx, umuLimit)
	defer cancel()
	umu, err = m.needUmu(ctx)
	if err != nil {
		return "", fmt.Errorf("cannot get umu, which starts Proton and the Steam runtime: %w", err)
	}
	return umu, nil
}

func runtimeDir() string {
	data := os.Getenv("XDG_DATA_HOME")
	if data == "" {
		home, _ := os.UserHomeDir()
		data = filepath.Join(home, ".local", "share")
	}
	return filepath.Join(data, "umu", steamRuntimeFolder)
}
