package backend

import (
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func gameNames(t *testing.T, b *Backend) []string {
	t.Helper()
	var names []string
	for _, game := range call(t, b, "games.list", nil)["games"].([]any) {
		names = append(names, game.(map[string]any)["name"].(string))
	}
	return names
}

func TestRestoredBackupReplacesTheLibrary(t *testing.T) {
	b := startBackend(t)
	_, exe := makeGame(t, 0o755)
	call(t, b, "games.save", map[string]any{"game": map[string]any{"name": "Celeste", "exec": exe}})
	file := filepath.Join(t.TempDir(), "backup.zip")
	call(t, b, "backup.create", map[string]any{"path": file})
	call(t, b, "games.save", map[string]any{"game": map[string]any{"name": "Limbo", "exec": exe}})
	require.ElementsMatch(t, []string{"Celeste", "Limbo"}, gameNames(t, b))

	assert.EqualValues(t, 1, call(t, b, "backup.restore", map[string]any{"path": file})["games"])
	assert.Equal(t, []string{"Celeste"}, gameNames(t, b))
	_, failure := request(t, b, "backup.restore", map[string]any{"path": exe})
	assert.NotEmpty(t, failure)
	assert.Equal(t, []string{"Celeste"}, gameNames(t, b))
}

func TestNoRestoreWhileAGameRuns(t *testing.T) {
	b := startBackend(t)
	_, exe := makeGame(t, 0o755)
	call(t, b, "games.save", map[string]any{"game": map[string]any{"name": "Celeste", "exec": exe}})
	file := filepath.Join(t.TempDir(), "backup.zip")
	call(t, b, "backup.create", map[string]any{"path": file})
	call(t, b, "games.launch", map[string]any{"id": b.library.List()[0].ID})

	_, failure := request(t, b, "backup.restore", map[string]any{"path": file})
	assert.Equal(t, errBackupWhilePlaying.Error(), failure)
}
