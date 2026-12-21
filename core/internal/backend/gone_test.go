package backend

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/allanabiud/dux-games/core/internal/library"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestGoneGames(t *testing.T) {
	b := startBackend(t)
	_, exe := makeGame(t, 0o755)
	here, err := b.library.Save(library.Game{Name: "Here", Exec: exe})
	require.NoError(t, err)
	_, elsewhere := makeGame(t, 0o755)
	moved, err := b.library.Save(library.Game{Name: "Moved", Exec: elsewhere})
	require.NoError(t, err)
	require.NoError(t, os.Remove(elsewhere))
	inSteam, err := b.library.Save(library.Game{Name: "Steam game", Launcher: "steam:10"})
	require.NoError(t, err)

	gone := func() map[string]bool {
		out := map[string]bool{}
		for _, g := range call(t, b, "games.list", nil)["games"].([]any) {
			game := g.(map[string]any)
			out[game["id"].(string)] = game["gone"] == true
		}
		return out
	}
	assert.Equal(t, map[string]bool{here.ID: false, moved.ID: true, inSteam.ID: true}, gone())

	// Installed in Steam later, which is seen once the launchers are read again.
	root := filepath.Join(os.Getenv("XDG_DATA_HOME"), "Steam/steamapps")
	require.NoError(t, os.MkdirAll(filepath.Join(root, "common/Game"), 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(root, "appmanifest_10.acf"), []byte(`"AppState" { "appid" "10" "name" "Game" "StateFlags" "4" "installdir" "Game" }`), 0o600))
	assert.True(t, gone()[inSteam.ID])
	b.launcherGames.at = b.launcherGames.at.Add(-launcherCheck)
	assert.False(t, gone()[inSteam.ID])
}
