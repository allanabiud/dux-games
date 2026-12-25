package backup

import (
	"archive/zip"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/allanabiud/dux-games/core/internal/library"
)

func dirs(t *testing.T) Dirs {
	t.Helper()
	return Dirs{Data: filepath.Join(t.TempDir(), "data"), Config: filepath.Join(t.TempDir(), "config")}
}

func put(t *testing.T, path, content string) {
	t.Helper()
	require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o755))
	require.NoError(t, os.WriteFile(path, []byte(content), 0o644))
}

func read(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	require.NoError(t, err)
	return string(data)
}

// libraryWith saves games into d.Data the way the app does, with a cover for the first.
func libraryWith(t *testing.T, d Dirs, names ...string) []library.Game {
	t.Helper()
	exe := filepath.Join(t.TempDir(), "start.sh")
	put(t, exe, "#!/bin/sh\n")
	l, err := library.Open(d.Data)
	require.NoError(t, err)
	var games []library.Game
	for _, name := range names {
		g, err := l.Save(library.Game{Name: name, Exec: exe, Collections: []string{"Platformers"}})
		require.NoError(t, err)
		games = append(games, g)
	}
	require.NoError(t, l.SetArt(games[0].ID, "grid", ".png", []byte("cover")))
	return games
}

func TestRestoreBringsBackTheLibraryArtworkAndSettings(t *testing.T) {
	d := dirs(t)
	libraryWith(t, d, "Celeste", "Limbo")
	put(t, filepath.Join(d.Config, "ui-settings.json"), `{"viewMode":"banner"}`)
	put(t, filepath.Join(d.Config, "default-runner"), "wine")
	put(t, filepath.Join(d.Config, "steamgriddb-key"), "secret")
	before := read(t, filepath.Join(d.Data, "library.json"))
	file := filepath.Join(t.TempDir(), "backup.zip")
	require.NoError(t, Create(file, d, time.Unix(1_800_000_000, 0)))

	// What changed after the backup is undone, and what was added goes.
	require.NoError(t, os.RemoveAll(d.Data))
	libraryWith(t, d, "Terraria")
	put(t, filepath.Join(d.Config, "ui-settings.json"), `{"viewMode":"icon"}`)
	require.NoError(t, os.Remove(filepath.Join(d.Config, "default-runner")))

	count, err := Restore(file, d)
	require.NoError(t, err)
	assert.Equal(t, 2, count)
	assert.Equal(t, before, read(t, filepath.Join(d.Data, "library.json")))
	assert.Equal(t, `{"viewMode":"banner"}`, read(t, filepath.Join(d.Config, "ui-settings.json")))
	assert.Equal(t, "wine", read(t, filepath.Join(d.Config, "default-runner")))
	assert.Equal(t, "secret", read(t, filepath.Join(d.Config, "steamgriddb-key")), "the key is neither saved nor removed")

	l, err := library.Open(d.Data)
	require.NoError(t, err)
	games := l.List()
	require.Len(t, games, 2)
	var cover string
	for _, g := range games {
		if g.Art["grid"] != "" {
			cover = g.Art["grid"]
		}
	}
	require.NotEmpty(t, cover)
	assert.Equal(t, "cover", read(t, cover))
	arts, err := os.ReadDir(filepath.Join(d.Data, "art"))
	require.NoError(t, err)
	assert.Len(t, arts, 1, "the artwork of games added since is gone")
	leftovers, err := filepath.Glob(filepath.Join(d.Data, ".restore-*"))
	require.NoError(t, err)
	assert.Empty(t, leftovers)
}

func TestBackupLeavesTheKeyOut(t *testing.T) {
	d := dirs(t)
	libraryWith(t, d, "Celeste")
	put(t, filepath.Join(d.Config, "steamgriddb-key"), "secret")
	file := filepath.Join(t.TempDir(), "backup.zip")
	require.NoError(t, Create(file, d, time.Now()))

	zr, err := zip.OpenReader(file)
	require.NoError(t, err)
	defer zr.Close()
	var names []string
	for _, f := range zr.File {
		names = append(names, f.Name)
	}
	assert.Contains(t, names, "data/library.json")
	assert.NotContains(t, names, "config/steamgriddb-key")
}

func zipWith(t *testing.T, files map[string]string) string {
	t.Helper()
	file := filepath.Join(t.TempDir(), "other.zip")
	f, err := os.Create(file)
	require.NoError(t, err)
	zw := zip.NewWriter(f)
	for name, content := range files {
		w, err := zw.Create(name)
		require.NoError(t, err)
		_, err = w.Write([]byte(content))
		require.NoError(t, err)
	}
	require.NoError(t, zw.Close())
	require.NoError(t, f.Close())
	return file
}

func TestRestoreRefusesOtherFilesAndLeavesTheLibrary(t *testing.T) {
	notZip := filepath.Join(t.TempDir(), "notes.txt")
	put(t, notZip, "hello")
	manifest := `{"app":"dgames","version":1}`
	cases := map[string]string{
		"not a zip":   notZip,
		"no manifest": zipWith(t, map[string]string{"data/library.json": `{"version":1,"games":[]}`}),
		"other app":   zipWith(t, map[string]string{manifestName: `{"app":"other","version":1}`, "data/library.json": `{"version":1,"games":[]}`}),
		"newer":       zipWith(t, map[string]string{manifestName: `{"app":"dgames","version":9}`, "data/library.json": `{"version":1,"games":[]}`}),
		"no library":  zipWith(t, map[string]string{manifestName: manifest}),
		"broken":      zipWith(t, map[string]string{manifestName: manifest, "data/library.json": `{`}),
		"outside":     zipWith(t, map[string]string{manifestName: manifest, "data/library.json": `{"version":1,"games":[]}`, "../escape": "x"}),
	}
	for name, file := range cases {
		t.Run(name, func(t *testing.T) {
			d := dirs(t)
			libraryWith(t, d, "Celeste")
			before := read(t, filepath.Join(d.Data, "library.json"))

			_, err := Restore(file, d)
			require.Error(t, err)
			assert.Equal(t, before, read(t, filepath.Join(d.Data, "library.json")))
			_, err = os.Stat(filepath.Join(filepath.Dir(d.Data), "escape"))
			assert.ErrorIs(t, err, os.ErrNotExist)
		})
	}
}

func TestReplaceWithSeesTheRestoredLibrary(t *testing.T) {
	d := dirs(t)
	libraryWith(t, d, "Celeste", "Limbo")
	file := filepath.Join(t.TempDir(), "backup.zip")
	require.NoError(t, Create(file, d, time.Now()))
	require.NoError(t, os.RemoveAll(d.Data))
	libraryWith(t, d, "Terraria")
	l, err := library.Open(d.Data)
	require.NoError(t, err)

	require.NoError(t, l.ReplaceWith(func() error {
		_, err := Restore(file, d)
		return err
	}))
	assert.Len(t, l.List(), 2)
}

func TestRestoreElsewherePointsTheArtworkThere(t *testing.T) {
	d := dirs(t)
	games := libraryWith(t, d, "Celeste")
	file := filepath.Join(t.TempDir(), "backup.zip")
	require.NoError(t, Create(file, d, time.Now()))

	other := dirs(t)
	_, err := Restore(file, other)
	require.NoError(t, err)
	l, err := library.Open(other.Data)
	require.NoError(t, err)
	g, err := l.Get(games[0].ID)
	require.NoError(t, err)
	assert.True(t, strings.HasPrefix(g.Art["grid"], filepath.Join(other.Data, "art")+"/"), g.Art["grid"])
	assert.Equal(t, "cover", read(t, g.Art["grid"]))
}

func TestRestoreAddsSaveBackupsAndKeepsNewerOnes(t *testing.T) {
	d := dirs(t)
	libraryWith(t, d, "Celeste")
	put(t, filepath.Join(d.Data, "saves", "g1", "20261201-100000.zip"), "old saves")
	put(t, filepath.Join(d.Data, "saves", "choices.json"), `{"g1":"Celeste"}`)
	file := filepath.Join(t.TempDir(), "backup.zip")
	require.NoError(t, Create(file, d, time.Now()))

	require.NoError(t, os.Remove(filepath.Join(d.Data, "saves", "g1", "20261201-100000.zip")))
	put(t, filepath.Join(d.Data, "saves", "g1", "20261224-100000.zip"), "newer saves")
	put(t, filepath.Join(d.Data, "saves", "choices.json"), `{"g1":"-"}`)

	_, err := Restore(file, d)
	require.NoError(t, err)
	assert.Equal(t, "old saves", read(t, filepath.Join(d.Data, "saves", "g1", "20261201-100000.zip")))
	assert.Equal(t, "newer saves", read(t, filepath.Join(d.Data, "saves", "g1", "20261224-100000.zip")))
	assert.Equal(t, `{"g1":"-"}`, read(t, filepath.Join(d.Data, "saves", "choices.json")), "what is there stays")
}
