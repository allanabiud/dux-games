package library

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func gameFile(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "start.sh")
	require.NoError(t, os.WriteFile(path, []byte("#!/bin/sh\n"), 0o755))
	return path
}

func TestSaveSurvivesReopenAndEditKeepsPlaytime(t *testing.T) {
	dir, exe := t.TempDir(), gameFile(t)
	l, err := Open(dir)
	require.NoError(t, err)
	g, err := l.Save(Game{Name: "  Limbo ", Exec: exe, Env: map[string]string{"A": "1"}})
	require.NoError(t, err)
	assert.Equal(t, "Limbo", g.Name)
	assert.Equal(t, filepath.Dir(exe), g.Dir)
	require.NoError(t, l.Update(g.ID, func(g *Game) { g.Playtime = 90 }))

	g.Name, g.Playtime = "LIMBO", 0
	_, err = l.Save(g)
	require.NoError(t, err)

	again, err := Open(dir)
	require.NoError(t, err)
	got, err := again.Get(g.ID)
	require.NoError(t, err)
	assert.Equal(t, "LIMBO", got.Name)
	assert.EqualValues(t, 90, got.Playtime)
	assert.Equal(t, map[string]string{"A": "1"}, got.Env)
}

func TestSaveRejectsBadInput(t *testing.T) {
	l, err := Open(t.TempDir())
	require.NoError(t, err)
	exe := gameFile(t)
	for name, g := range map[string]Game{
		"no name":       {Exec: exe},
		"relative path": {Name: "x", Exec: "start.sh"},
		"missing file":  {Name: "x", Exec: exe + ".nope"},
		"folder":        {Name: "x", Exec: filepath.Dir(exe)},
		"open quote":    {Name: "x", Exec: exe, Args: `"a`},
		"bad variable":  {Name: "x", Exec: exe, Env: map[string]string{"A=B": ""}},
	} {
		_, err := l.Save(g)
		assert.Error(t, err, name)
	}
	assert.Empty(t, l.List())
}

func TestRemoveDeletesArtButNotTheGame(t *testing.T) {
	l, err := Open(t.TempDir())
	require.NoError(t, err)
	exe := gameFile(t)
	g, err := l.Save(Game{Name: "x", Exec: exe})
	require.NoError(t, err)
	require.NoError(t, l.SetArt(g.ID, "grid", ".png", []byte("one")))
	first, _ := l.Get(g.ID)
	require.NoError(t, l.SetArt(g.ID, "grid", ".png", []byte("two")))
	second, _ := l.Get(g.ID)
	assert.NoFileExists(t, first.Art["grid"])
	assert.FileExists(t, second.Art["grid"])

	require.NoError(t, l.Remove(g.ID))
	assert.NoFileExists(t, second.Art["grid"])
	assert.FileExists(t, exe)
	assert.ErrorIs(t, l.Remove(g.ID), ErrNotFound)
}

func TestCorruptLibraryIsNotOverwritten(t *testing.T) {
	dir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dir, "library.json"), []byte("{oops"), 0o600))
	_, err := Open(dir)
	assert.Error(t, err)
}

func TestSplitArgs(t *testing.T) {
	got, err := SplitArgs(`-w  "two words" 'a\b' c\ d ""`)
	require.NoError(t, err)
	assert.Equal(t, []string{"-w", "two words", `a\b`, "c d", ""}, got)
}

func TestWindowsGamesGetAPrefix(t *testing.T) {
	dir := t.TempDir()
	exe := filepath.Join(t.TempDir(), "Game.EXE")
	require.NoError(t, os.WriteFile(exe, []byte("MZ"), 0o644))
	l, err := Open(dir)
	require.NoError(t, err)
	version := func() string {
		data, err := os.ReadFile(filepath.Join(dir, "library.json"))
		require.NoError(t, err)
		return string(data)
	}
	_, err = l.Save(Game{Name: "Linux", Exec: gameFile(t), Runner: "wine"})
	require.NoError(t, err)
	assert.Contains(t, version(), `"version": 1`)
	assert.Empty(t, l.List()[0].Runner)

	first, err := l.Save(Game{Name: "Ori: Blind/Forest!", Exec: exe, Platform: Windows})
	require.NoError(t, err)
	assert.Contains(t, version(), `"version": 2`)
	assert.Equal(t, filepath.Join(dir, "prefixes", "ori-blind-forest-"+first.ID), first.Prefix)
	assert.Empty(t, l.SharingPrefix(first.ID))

	first.Name = "Renamed"
	renamed, err := l.Save(first)
	require.NoError(t, err)
	assert.Equal(t, first.Prefix, renamed.Prefix)

	second, err := l.Save(Game{Name: "../..", Exec: exe, Platform: Windows, Prefix: first.Prefix})
	require.NoError(t, err)
	assert.Equal(t, []string{"../.."}, names(l.SharingPrefix(first.ID)))
	assert.Equal(t, []string{"Renamed"}, names(l.SharingPrefix(second.ID)))
	assert.Equal(t, "game", slug(second.Name))
}

func TestNewPrefixGoesWhereItIsWanted(t *testing.T) {
	exe, elsewhere := filepath.Join(t.TempDir(), "Game.exe"), t.TempDir()
	require.NoError(t, os.WriteFile(exe, []byte("MZ"), 0o644))
	l, err := Open(t.TempDir())
	require.NoError(t, err)
	l.PrefixDir = func() string { return elsewhere }
	id, prefix := l.NewPrefix("Game")
	assert.Equal(t, filepath.Join(elsewhere, "game-"+id), prefix)

	added, err := l.Add(id, Game{Name: "Game", Exec: exe, Platform: Windows, Prefix: prefix, Dlls: map[string]string{"winhttp": "n,b"}})
	require.NoError(t, err)
	assert.Equal(t, prefix, added.Prefix)
	added.Dlls = map[string]string{"dxgi.dll": ""}
	saved, err := l.Save(added)
	require.NoError(t, err)
	assert.Equal(t, added.Dlls, saved.Dlls)
	for name, order := range map[string]string{"a;b": "n", "winhttp": "x"} {
		added.Dlls = map[string]string{name: order}
		_, err = l.Save(added)
		assert.Error(t, err)
	}
}

func TestWindowsGamesNeedAWindowsProgram(t *testing.T) {
	l, err := Open(t.TempDir())
	require.NoError(t, err)
	_, err = l.Save(Game{Name: "x", Exec: gameFile(t), Platform: Windows})
	assert.ErrorContains(t, err, ".exe")
	_, err = l.Save(Game{Name: "x", Exec: gameFile(t), Platform: "amiga"})
	assert.Error(t, err)
}

func names(games []Game) []string {
	out := []string{}
	for _, g := range games {
		out = append(out, g.Name)
	}
	return out
}
