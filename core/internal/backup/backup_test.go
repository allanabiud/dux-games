package backup

import (
	"archive/zip"
	"os"
	"path/filepath"
	"slices"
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

func TestRestoreBringsBackTheLibraryAndSettings(t *testing.T) {
	d := dirs(t)
	libraryWith(t, d, "Celeste", "Limbo")
	put(t, filepath.Join(d.Config, "ui-settings.json"), `{"viewMode":"banner"}`)
	put(t, filepath.Join(d.Config, "default-runner"), "wine")
	put(t, filepath.Join(d.Config, "steamgriddb-key"), "secret")
	before := read(t, filepath.Join(d.Data, "library.json"))
	file := filepath.Join(t.TempDir(), "backup.zip")
	require.NoError(t, Create(file, d, Everything, time.Unix(1_800_000_000, 0)))

	assert.False(t, slices.ContainsFunc(zipNames(t, file), func(name string) bool { return strings.HasPrefix(name, "data/art/") }), "artwork stays out")

	// What changed after the backup is undone, and what was added goes, with its artwork.
	libraryWith(t, d, "Terraria")
	put(t, filepath.Join(d.Config, "ui-settings.json"), `{"viewMode":"icon"}`)
	require.NoError(t, os.Remove(filepath.Join(d.Config, "default-runner")))

	result, err := Restore(file, d)
	require.NoError(t, err)
	assert.Equal(t, 2, result.Games)
	assert.Equal(t, Everything, result.Parts)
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
	assert.Len(t, arts, 1, "the artwork here is kept for the backup's games, and that of games added since is gone")
	leftovers, err := filepath.Glob(filepath.Join(d.Data, ".restore-*"))
	require.NoError(t, err)
	assert.Empty(t, leftovers)
}

func TestBackupLeavesTheKeyOut(t *testing.T) {
	d := dirs(t)
	libraryWith(t, d, "Celeste")
	put(t, filepath.Join(d.Config, "steamgriddb-key"), "secret")
	file := filepath.Join(t.TempDir(), "backup.zip")
	require.NoError(t, Create(file, d, Everything, time.Now()))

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
	require.NoError(t, Create(file, d, Everything, time.Now()))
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

func TestRestoreElsewhereForgetsTheArtworkToFetchItAgain(t *testing.T) {
	d := dirs(t)
	games := libraryWith(t, d, "Celeste")
	file := filepath.Join(t.TempDir(), "backup.zip")
	require.NoError(t, Create(file, d, Everything, time.Now()))

	other := dirs(t)
	_, err := Restore(file, other)
	require.NoError(t, err)
	l, err := library.Open(other.Data)
	require.NoError(t, err)
	g, err := l.Get(games[0].ID)
	require.NoError(t, err)
	assert.Empty(t, g.Art)
}

func TestOlderBackupsBringTheirArtwork(t *testing.T) {
	d := dirs(t)
	games := libraryWith(t, d, "Celeste")
	here, err := library.Open(d.Data)
	require.NoError(t, err)
	stored, err := here.Get(games[0].ID)
	require.NoError(t, err)
	cover, err := filepath.Rel(d.Data, stored.Art["grid"])
	require.NoError(t, err)
	file := zipWith(t, map[string]string{
		manifestName:                      `{"app":"dgames","version":1,"data":"` + d.Data + `"}`,
		"data/library.json":               read(t, filepath.Join(d.Data, "library.json")),
		"data/" + filepath.ToSlash(cover): "cover",
	})

	other := dirs(t)
	result, err := Restore(file, other)
	require.NoError(t, err)
	assert.Equal(t, Everything, result.Parts)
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
	put(t, filepath.Join(d.Data, "saves", "choices.json"), `{"g1":"Celeste","g2":"Hollow Knight"}`)
	put(t, filepath.Join(d.Data, "saves", "folders.json"), `{"g2":["<home>/saves"]}`)
	file := filepath.Join(t.TempDir(), "backup.zip")
	require.NoError(t, Create(file, d, Everything, time.Now()))

	require.NoError(t, os.Remove(filepath.Join(d.Data, "saves", "g1", "20261201-100000.zip")))
	put(t, filepath.Join(d.Data, "saves", "g1", "20261224-100000.zip"), "newer saves")
	put(t, filepath.Join(d.Data, "saves", "choices.json"), `{"g1":"-"}`)

	result, err := Restore(file, d)
	require.NoError(t, err)
	assert.Equal(t, "old saves", read(t, filepath.Join(d.Data, "saves", "g1", "20261201-100000.zip")))
	assert.Equal(t, "newer saves", read(t, filepath.Join(d.Data, "saves", "g1", "20261224-100000.zip")))
	assert.Equal(t, map[string]string{"g1": "20261201-100000.zip"}, result.Saved, "the newest the backup brought")
	assert.JSONEq(t, `{"g1":"-","g2":"Hollow Knight"}`, read(t, filepath.Join(d.Data, "saves", "choices.json")), "what is set here stays, and the other games come in")
	assert.JSONEq(t, `{"g2":["<home>/saves"]}`, read(t, filepath.Join(d.Data, "saves", "folders.json")))
}

func TestRestoreRenamesADifferentBackupOfTheSameName(t *testing.T) {
	d := dirs(t)
	libraryWith(t, d, "Celeste")
	put(t, filepath.Join(d.Data, "saves", "g1", "20261201-100000.zip"), "from the backup")
	file := filepath.Join(t.TempDir(), "backup.zip")
	require.NoError(t, Create(file, d, Parts{Saves: true}, time.Now()))
	put(t, filepath.Join(d.Data, "saves", "g1", "20261201-100000.zip"), "made here")

	result, err := Restore(file, d)
	require.NoError(t, err)
	assert.Equal(t, "made here", read(t, filepath.Join(d.Data, "saves", "g1", "20261201-100000.zip")))
	assert.Equal(t, "from the backup", read(t, filepath.Join(d.Data, "saves", "g1", "20261201-100000-2.zip")))
	assert.Equal(t, map[string]string{"g1": "20261201-100000-2.zip"}, result.Saved)

	_, err = Restore(file, d)
	require.NoError(t, err)
	entries, err := os.ReadDir(filepath.Join(d.Data, "saves", "g1"))
	require.NoError(t, err)
	assert.Len(t, entries, 2, "the same file again is no new one")
}

func TestSavesTooLargeToRestoreAreRefused(t *testing.T) {
	d := dirs(t)
	libraryWith(t, d, "Celeste")
	big := filepath.Join(d.Data, "saves", "g1", "20261201-100000.zip")
	put(t, big, "")
	require.NoError(t, os.Truncate(big, maxUnpacked))
	assert.ErrorIs(t, Create(filepath.Join(t.TempDir(), "backup.zip"), d, Everything, time.Now()), ErrTooLarge)
	require.NoError(t, Create(filepath.Join(t.TempDir(), "app.zip"), d, Parts{App: true}, time.Now()))
}

func TestSavesOnlyAndAppOnly(t *testing.T) {
	d := dirs(t)
	libraryWith(t, d, "Celeste")
	put(t, filepath.Join(d.Data, "saves", "g1", "a.zip"), "saves of g1")
	put(t, filepath.Join(d.Data, "saves", "choices.json"), "{}")
	savesFile := filepath.Join(t.TempDir(), "saves.zip")
	appFile := filepath.Join(t.TempDir(), "app.zip")
	require.NoError(t, Create(savesFile, d, Parts{Saves: true}, time.Now()))
	require.NoError(t, Create(appFile, d, Parts{App: true}, time.Now()))
	assert.Error(t, Create(filepath.Join(t.TempDir(), "none.zip"), d, Parts{}, time.Now()))

	parts, _, err := Inspect(savesFile)
	require.NoError(t, err)
	assert.Equal(t, Parts{Saves: true}, parts)
	names := zipNames(t, savesFile)
	assert.Contains(t, names, "data/saves/g1/a.zip")
	assert.NotContains(t, names, "data/library.json")
	assert.NotContains(t, zipNames(t, appFile), "data/saves/g1/a.zip")

	before := read(t, filepath.Join(d.Data, "library.json"))
	require.NoError(t, os.RemoveAll(filepath.Join(d.Data, "saves")))
	result, err := Restore(savesFile, d)
	require.NoError(t, err)
	assert.Equal(t, map[string]string{"g1": "a.zip"}, result.Saved)
	assert.Zero(t, result.Games)
	assert.Equal(t, "saves of g1", read(t, filepath.Join(d.Data, "saves", "g1", "a.zip")))
	assert.Equal(t, before, read(t, filepath.Join(d.Data, "library.json")), "the library is left alone")

	require.NoError(t, os.RemoveAll(filepath.Join(d.Data, "saves")))
	result, err = Restore(appFile, d)
	require.NoError(t, err)
	assert.Equal(t, 1, result.Games)
	assert.Empty(t, result.Saved)
	assert.NoDirExists(t, filepath.Join(d.Data, "saves"))
}

func zipNames(t *testing.T, file string) []string {
	t.Helper()
	zr, err := zip.OpenReader(file)
	require.NoError(t, err)
	defer zr.Close()
	var names []string
	for _, f := range zr.File {
		names = append(names, f.Name)
	}
	return names
}

func TestTheBackupFolder(t *testing.T) {
	d := dirs(t)
	libraryWith(t, d, "Celeste")
	folder := filepath.Join(t.TempDir(), "Backups", "Dux Games")
	now := time.Date(2026, 12, 25, 21, 0, 0, 0, time.Local)
	assert.Equal(t, "dux-games-auto-2026-12-25-210000-everything.zip", Name(Everything, true, now))
	assert.Equal(t, "dux-games-manual-2026-12-25-210000-saves.zip", Name(Parts{Saves: true}, false, now))

	due, err := Due(folder, 7*24*time.Hour, now)
	require.NoError(t, err)
	assert.True(t, due, "with no backups yet")
	for day := range 4 {
		at := now.AddDate(0, 0, day)
		require.NoError(t, Create(filepath.Join(folder, Name(Everything, true, at)), d, Everything, at))
	}
	manual := now.AddDate(0, 0, -30)
	require.NoError(t, Create(filepath.Join(folder, Name(Parts{App: true}, false, manual)), d, Parts{App: true}, manual))
	put(t, filepath.Join(folder, "notes.zip"), "not a backup")

	files, err := List(folder)
	require.NoError(t, err)
	require.Len(t, files, 5)
	assert.True(t, files[0].Auto)
	assert.Equal(t, now.AddDate(0, 0, 3).UTC(), files[0].Created.UTC())
	assert.False(t, files[4].Auto)
	assert.False(t, files[4].Saves)

	due, err = Due(folder, 7*24*time.Hour, now.AddDate(0, 0, 5))
	require.NoError(t, err)
	assert.False(t, due)
	due, err = Due(folder, 24*time.Hour, now.AddDate(0, 0, 5))
	require.NoError(t, err)
	assert.True(t, due)

	require.NoError(t, Prune(folder, 2))
	files, err = List(folder)
	require.NoError(t, err)
	assert.Len(t, files, 3, "two automatic ones and the one made by hand")

	assert.ErrorIs(t, Delete(folder, "notes.zip"), ErrNotBackup)
	require.NoError(t, Delete(folder, files[2].Name))
	assert.FileExists(t, filepath.Join(folder, "notes.zip"))
}

// Backups named before the kind came first are still told apart.
func TestOldBackupNamesKeepTheirKind(t *testing.T) {
	d := dirs(t)
	libraryWith(t, d, "Celeste")
	folder := t.TempDir()
	at := time.Date(2026, 12, 20, 9, 0, 0, 0, time.Local)
	require.NoError(t, Create(filepath.Join(folder, "dux-games-2026-12-20-090000-auto-everything.zip"), d, Everything, at))
	require.NoError(t, Create(filepath.Join(folder, "dux-games-2026-12-19-090000-everything.zip"), d, Everything, at.AddDate(0, 0, -1)))

	files, err := List(folder)
	require.NoError(t, err)
	require.Len(t, files, 2)
	assert.True(t, files[0].Auto)
	assert.False(t, files[1].Auto)
}
