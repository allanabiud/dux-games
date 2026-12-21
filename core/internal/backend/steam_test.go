package backend

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/allanabiud/dux-games/core/internal/launchers"
	"github.com/allanabiud/dux-games/core/internal/library"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSteamAddAndRemove(t *testing.T) {
	b := startBackend(t)
	open := true
	before := launchers.SteamOpen
	launchers.SteamOpen = func() bool { return open }
	t.Cleanup(func() { launchers.SteamOpen = before })
	root := filepath.Join(os.Getenv("XDG_DATA_HOME"), "Steam")
	require.NoError(t, os.MkdirAll(filepath.Join(root, "steamapps"), 0o755))
	require.NoError(t, os.MkdirAll(filepath.Join(root, "userdata/12/config"), 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(root, "userdata/12/config/localconfig.vdf"), nil, 0o600))
	bin := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(bin, "dgames"), nil, 0o755))
	t.Setenv("PATH", bin)
	_, exe := makeGame(t, 0o755)
	game, err := b.library.Save(library.Game{Name: "Game", Exec: exe})
	require.NoError(t, err)

	id := map[string]any{"id": game.ID}
	assert.Equal(t, true, call(t, b, "steam.add", id)["steamOpen"])
	assert.Empty(t, launchers.InSteam())
	open = false
	assert.NotContains(t, call(t, b, "steam.add", id), "steamOpen")
	assert.True(t, launchers.InSteam()[game.ID])
	call(t, b, "steam.remove", id)
	assert.Empty(t, launchers.InSteam())

	call(t, b, "steam.add", id)
	assert.Equal(t, false, call(t, b, "games.remove", id)["leftInSteam"])
	assert.Empty(t, launchers.InSteam())
}

func TestOverlayEnv(t *testing.T) {
	env := overlayEnv(map[string]any{"env": map[string]any{"LD_PRELOAD": "/steam/overlay.so", "SteamGameId": "7", "PATH": "/evil"}})
	assert.Equal(t, map[string]string{"LD_PRELOAD": "/steam/overlay.so", "SteamGameId": "7"}, env)
	assert.Empty(t, overlayEnv(map[string]any{}))
	game := library.Game{Env: map[string]string{"LD_PRELOAD": "/own.so", "SteamGameId": "1"}}
	addEnv(&game, env)
	assert.Equal(t, map[string]string{"LD_PRELOAD": "/own.so:/steam/overlay.so", "SteamGameId": "1"}, game.Env)
}
