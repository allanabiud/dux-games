package compat

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/allanabiud/dux-games/core/internal/library"
)

func TestSteamRuntime(t *testing.T) {
	m, _ := setupManager(t, nil)
	data := t.TempDir()
	t.Setenv("XDG_DATA_HOME", data)
	t.Setenv("PRESSURE_VESSEL_FILESYSTEMS_RW", "")
	game := library.Game{Exec: "/mnt/games/Old Game/game.x86_64", Env: map[string]string{"SDL_VIDEODRIVER": "x11"}}

	launch, err := m.InRuntime(t.Context(), game)
	require.NoError(t, err)
	umu, err := exec.LookPath("umu-run")
	require.NoError(t, err)
	assert.Equal(t, []string{umu}, launch.Command)
	assert.True(t, launch.New, "the runtime comes with the first start")
	assert.Equal(t, map[string]string{
		"UMU_NO_PROTON": "1", "PROTONPATH": "umu-sniper", "GAMEID": "umu-default", "UMU_RUNTIME_UPDATE": "0",
		"PRESSURE_VESSEL_FILESYSTEMS_RW": "/mnt/games/Old Game", "SDL_VIDEODRIVER": "x11",
	}, launch.Env)

	require.NoError(t, os.MkdirAll(filepath.Join(data, "umu", "steamrt3"), 0o755))
	launch, err = m.InRuntime(t.Context(), game)
	require.NoError(t, err)
	assert.False(t, launch.New)
}
