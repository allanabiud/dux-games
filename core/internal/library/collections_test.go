package library

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestCollections(t *testing.T) {
	dir := t.TempDir()
	exec := filepath.Join(dir, "game")
	require.NoError(t, os.WriteFile(exec, nil, 0o755))
	l, err := Open(dir)
	require.NoError(t, err)
	var ids []string
	for _, name := range []string{"A", "B"} {
		saved, err := l.Save(Game{Name: name, Exec: exec})
		require.NoError(t, err)
		ids = append(ids, saved.ID)
	}
	of := func(i int) []string {
		again, err := Open(dir)
		require.NoError(t, err)
		game, err := again.Get(ids[i])
		require.NoError(t, err)
		return game.Collections
	}

	require.NoError(t, l.SetCollections(ids[0], []string{" RPG ", "Co-op", "RPG"}))
	require.NoError(t, l.SetCollections(ids[1], []string{"rpg", "Short"}))
	assert.Equal(t, []string{"RPG", "Co-op"}, of(0))
	assert.Equal(t, []string{"RPG", "Short"}, of(1))
	require.ErrorIs(t, l.SetCollections("gone", nil), ErrNotFound)
	require.Error(t, l.SetCollections(ids[0], []string{" "}))
	require.Error(t, l.SetCollections(ids[0], []string{strings.Repeat("x", 61)}))

	edited, err := l.Get(ids[0])
	require.NoError(t, err)
	edited.Collections = nil
	_, err = l.Save(edited)
	require.NoError(t, err)
	assert.Equal(t, []string{"RPG", "Co-op"}, of(0), "editing a game keeps its collections")

	require.NoError(t, l.RenameCollection("RPG", "rpg"))
	assert.Equal(t, []string{"rpg", "Co-op"}, of(0))
	require.NoError(t, l.RenameCollection("Co-op", "RPG"))
	assert.Equal(t, []string{"rpg"}, of(0))
	require.NoError(t, l.RenameCollection("rpg", ""))
	assert.Empty(t, of(0))
	assert.Equal(t, []string{"Short"}, of(1))
	require.Error(t, l.RenameCollection("Short", "  "))
}
