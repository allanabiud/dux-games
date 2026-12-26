package library

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func touch(t *testing.T, path string) {
	t.Helper()
	require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o755))
	require.NoError(t, os.WriteFile(path, nil, 0o755))
}

// The prefixes were in Prefixes/lutris and are now in Prefixes, one of them left behind.
func movedPrefixes(t *testing.T) (*Library, string, []Game) {
	root := t.TempDir()
	lib, err := Open(filepath.Join(root, "data"))
	require.NoError(t, err)
	var games []Game
	for _, name := range []string{"Hades", "Batman", "Limbo"} {
		exe := filepath.Join(root, "Prefixes", "lutris", name, "drive_c", name+".exe")
		touch(t, exe)
		g, err := lib.Add(name, Game{Name: name, Exec: exe, Platform: Windows, Prefix: filepath.Join(root, "Prefixes", "lutris", name)})
		require.NoError(t, err)
		games = append(games, g)
	}
	for _, name := range []string{"Hades", "Batman"} {
		require.NoError(t, os.Rename(filepath.Join(root, "Prefixes", "lutris", name), filepath.Join(root, "Prefixes", name)))
	}
	require.NoError(t, os.RemoveAll(filepath.Join(root, "Prefixes", "lutris")))
	return lib, root, games
}

func TestFoldersOffersTheMovedOne(t *testing.T) {
	lib, root, _ := movedPrefixes(t)
	native := filepath.Join(root, "Games", "Celeste", "Celeste")
	touch(t, native)
	_, err := lib.Add("Celeste", Game{Name: "Celeste", Exec: native})
	require.NoError(t, err)

	assert.Equal(t, []Folder{{Path: filepath.Join(root, "Prefixes", "lutris"), Games: 3, Missing: 3}}, Folders(lib.List(), MovePrefix))
	assert.Equal(t, 3, Missing(lib.List(), MovePrefix))
	assert.Equal(t, []Folder{
		{Path: filepath.Join(root, "Prefixes", "lutris"), Games: 3, Missing: 3},
		{Path: filepath.Join(root, "Games"), Games: 1},
	}, Folders(lib.List(), MoveInstall))
}

func TestMovesSaysWhatIsFound(t *testing.T) {
	lib, root, _ := movedPrefixes(t)
	from, to := filepath.Join(root, "Prefixes", "lutris"), filepath.Join(root, "Prefixes")

	moves := Moves(lib.List(), MovePrefix, from, to)
	require.Len(t, moves, 3)
	assert.Equal(t, []string{"Batman", "Hades", "Limbo"}, []string{moves[0].Name, moves[1].Name, moves[2].Name})
	assert.Equal(t, []bool{true, true, false}, []bool{moves[0].Found, moves[1].Found, moves[2].Found})
	assert.Equal(t, filepath.Join(to, "Batman"), moves[0].To)
	assert.Empty(t, Moves(lib.List(), MovePrefix, filepath.Join(root, "Prefixes", "lut"), to))
}

func TestMigrateRewritesEveryPathInside(t *testing.T) {
	lib, root, games := movedPrefixes(t)
	from, to := filepath.Join(root, "Prefixes", "lutris"), filepath.Join(root, "Prefixes")

	n, err := lib.Migrate([]string{games[0].ID}, from, to)
	require.NoError(t, err)
	assert.Equal(t, 1, n)
	moved, err := lib.Get(games[0].ID)
	require.NoError(t, err)
	assert.Equal(t, filepath.Join(to, "Hades", "drive_c", "Hades.exe"), moved.Exec)
	assert.Equal(t, filepath.Join(to, "Hades", "drive_c"), moved.Dir)
	assert.Equal(t, filepath.Join(to, "Hades"), moved.Prefix)
	left, err := lib.Get(games[1].ID)
	require.NoError(t, err)
	assert.Equal(t, filepath.Join(from, "Batman"), left.Prefix)

	reopened, err := Open(filepath.Join(root, "data"))
	require.NoError(t, err)
	again, err := reopened.Get(games[0].ID)
	require.NoError(t, err)
	assert.Equal(t, moved.Prefix, again.Prefix)

	_, err = lib.Migrate(nil, from, from)
	assert.ErrorIs(t, err, errSameFolder)
	_, err = lib.Migrate(nil, "relative", to)
	assert.Error(t, err)
}

func TestSetRunnerOnlyChangesWindowsGames(t *testing.T) {
	lib, root, games := movedPrefixes(t)
	touch(t, filepath.Join(root, "Celeste"))
	native, err := lib.Add("Celeste", Game{Name: "Celeste", Exec: filepath.Join(root, "Celeste")})
	require.NoError(t, err)

	n, err := lib.SetRunner([]string{games[0].ID, native.ID}, "latest:GE-Proton")
	require.NoError(t, err)
	assert.Equal(t, 2, n)
	changed, _ := lib.Get(games[0].ID)
	assert.Equal(t, "latest:GE-Proton", changed.Runner)
	kept, _ := lib.Get(native.ID)
	assert.Empty(t, kept.Runner)
}
