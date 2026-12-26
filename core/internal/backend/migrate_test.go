package backend

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/allanabiud/dux-games/core/internal/backup"
	"github.com/allanabiud/dux-games/core/internal/library"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestMigrateAMovedGamesFolder(t *testing.T) {
	b := startBackend(t)
	dir, exe := makeGame(t, 0o755)
	game, err := b.library.Save(library.Game{Name: "Moved", Exec: exe})
	require.NoError(t, err)
	to := dir + "-moved"
	require.NoError(t, os.Rename(dir, to))

	folders := call(t, b, "migrate.folders", map[string]any{"kind": "install"})
	assert.InDelta(t, 1, folders["missing"], 0)
	offered := folders["folders"].([]any)[0].(map[string]any)
	assert.Equal(t, dir, offered["path"])

	preview := call(t, b, "migrate.preview", map[string]any{"kind": "install", "from": dir, "to": to})["games"].([]any)
	require.Len(t, preview, 1)
	assert.Equal(t, true, preview[0].(map[string]any)["found"])

	result := call(t, b, "migrate.apply", map[string]any{"from": dir, "to": to, "ids": []any{game.ID}})
	assert.InDelta(t, 1, result["moved"], 0)
	moved, err := b.library.Get(game.ID)
	require.NoError(t, err)
	rel, err := filepath.Rel(dir, exe)
	require.NoError(t, err)
	assert.Equal(t, filepath.Join(to, rel), moved.Exec)

	backups, err := backup.List(b.backupFolder())
	require.NoError(t, err)
	assert.Len(t, backups, 1)
}

func TestMigrateRunnerTakesOnlyKnownOnes(t *testing.T) {
	b := startBackend(t)
	exe := filepath.Join(t.TempDir(), "game.exe")
	require.NoError(t, os.WriteFile(exe, nil, 0o644))
	game, err := b.library.Save(library.Game{Name: "Windows game", Exec: exe, Platform: library.Windows})
	require.NoError(t, err)

	_, failure := request(t, b, "migrate.runner", map[string]any{"to": "nowhere", "ids": []any{game.ID}})
	assert.Equal(t, errUnknownRunner.Error(), failure)

	call(t, b, "migrate.runner", map[string]any{"to": "latest:GE-Proton", "ids": []any{game.ID}})
	changed, err := b.library.Get(game.ID)
	require.NoError(t, err)
	assert.Equal(t, "latest:GE-Proton", changed.Runner)
}
