package backend

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/allanabiud/dux-games/core/internal/library"
	"github.com/allanabiud/dux-games/core/internal/saves"
)

const locations = `---
Saver:
  files:
    "<xdgData>/Saver":
      tags:
        - save
      when:
        - os: linux
Prefixed:
  files:
    "<winAppData>/Prefixed":
      tags:
        - save
Saver Deluxe:
  files:
    "<xdgData>/Deluxe":
      tags:
        - save
`

// saveLocations serves a small manifest, so that no test reaches the internet.
func saveLocations(t *testing.T) (string, *http.Client) {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(locations))
	}))
	t.Cleanup(server.Close)
	return server.URL, server.Client()
}

func addSaver(t *testing.T, b *Backend, script string) (string, string) {
	t.Helper()
	exe := filepath.Join(t.TempDir(), "saver", "start.sh")
	require.NoError(t, os.MkdirAll(filepath.Dir(exe), 0o755))
	require.NoError(t, os.WriteFile(exe, []byte(script), 0o755))
	id := call(t, b, "games.save", map[string]any{"game": map[string]any{"name": "Saver", "exec": exe}})["id"].(string)
	save := filepath.Join(os.Getenv("XDG_DATA_HOME"), "Saver", "slot.sav")
	require.NoError(t, os.MkdirAll(filepath.Dir(save), 0o755))
	require.NoError(t, os.WriteFile(save, []byte("level 1"), 0o644))
	return id, save
}

func TestSavesBackUpAndRestore(t *testing.T) {
	b := startBackend(t)
	id, save := addSaver(t, b, "#!/bin/sh\n")
	assert.Equal(t, false, call(t, b, "saves.status", nil)["ready"])

	found := call(t, b, "saves.find", map[string]any{"id": id})
	assert.Equal(t, true, call(t, b, "saves.status", nil)["ready"])
	assert.Equal(t, "Saver", found["entry"])
	assert.Len(t, found["files"], 1)
	assert.Empty(t, found["backups"])

	assert.Equal(t, true, call(t, b, "saves.backup", map[string]any{"id": id})["made"])
	assert.Equal(t, false, call(t, b, "saves.backup", map[string]any{"id": id})["made"])
	backups := call(t, b, "saves.find", map[string]any{"id": id})["backups"].([]any)
	require.Len(t, backups, 1)

	require.NoError(t, os.WriteFile(save, []byte("level 0"), 0o644))
	file := backups[0].(map[string]any)["file"]
	assert.EqualValues(t, 1, call(t, b, "saves.restore", map[string]any{"id": id, "file": file})["files"])
	data, err := os.ReadFile(save)
	require.NoError(t, err)
	assert.Equal(t, "level 1", string(data))
	assert.Len(t, call(t, b, "saves.find", map[string]any{"id": id})["backups"], 2)

	assert.Equal(t, []any{"Saver", "Saver Deluxe"}, call(t, b, "saves.search", map[string]any{"query": "saver"})["names"])
	call(t, b, "saves.choose", map[string]any{"id": id, "entry": "Saver Deluxe"})
	found = call(t, b, "saves.find", map[string]any{"id": id})
	assert.Equal(t, "Saver Deluxe", found["entry"])
	assert.Empty(t, found["files"])
}

func TestSavesFromAFolderAddedByHand(t *testing.T) {
	b := startBackend(t)
	id, _ := addSaver(t, b, "#!/bin/sh\n")
	call(t, b, "saves.choose", map[string]any{"id": id, "entry": "-"})
	found := call(t, b, "saves.find", map[string]any{"id": id})
	assert.Equal(t, false, found["covered"])
	assert.Empty(t, found["files"])

	folder := filepath.Join(os.Getenv("XDG_DATA_HOME"), "love", "Saver")
	require.NoError(t, os.MkdirAll(folder, 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(folder, "save.jkr"), []byte("ante 3"), 0o644))
	call(t, b, "saves.addFolder", map[string]any{"id": id, "path": folder})
	found = call(t, b, "saves.find", map[string]any{"id": id})
	assert.Equal(t, []any{map[string]any{"logical": "<xdgData>/love/Saver", "path": folder}}, found["folders"])
	assert.Len(t, found["files"], 1)

	_, failure := request(t, b, "saves.addFolder", map[string]any{"id": id, "path": "/usr"})
	assert.NotEmpty(t, failure)
	call(t, b, "saves.removeFolder", map[string]any{"id": id, "folder": "<xdgData>/love/Saver"})
	assert.Empty(t, call(t, b, "saves.find", map[string]any{"id": id})["folders"])
}

func TestSavesBackedUpWhenTheGameEnds(t *testing.T) {
	shortRun = 0
	t.Cleanup(func() { shortRun = time.Minute })
	b := startBackend(t)
	require.NoError(t, os.WriteFile(b.settingsPath, []byte(`{"autoBackup": false}`), 0o644))
	id, _ := addSaver(t, b, "#!/bin/sh\nexit 0\n")
	call(t, b, "games.launch", map[string]any{"id": id})
	require.Eventually(t, func() bool {
		backups, err := b.saves.List(id)
		return err == nil && len(backups) == 1
	}, 10*time.Second, 50*time.Millisecond)
}

func TestNoSavesBackupAfterAShortRun(t *testing.T) {
	b := startBackend(t)
	require.NoError(t, os.WriteFile(b.settingsPath, []byte(`{"autoBackup": false}`), 0o644))
	id, _ := addSaver(t, b, "#!/bin/sh\nexit 0\n")
	call(t, b, "games.launch", map[string]any{"id": id})
	require.Eventually(t, func() bool { return len(b.runner.Running()) == 0 }, 5*time.Second, 20*time.Millisecond)
	time.Sleep(300 * time.Millisecond)
	backups, err := b.saves.List(id)
	require.NoError(t, err)
	assert.Empty(t, backups, "a game that failed to start has nothing better to keep")
}

func TestNoSavesBackupWhenTurnedOff(t *testing.T) {
	b := startBackend(t)
	require.NoError(t, os.WriteFile(b.settingsPath, []byte(`{"autoBackup": false, "backUpSaves": false}`), 0o644))
	id, _ := addSaver(t, b, "#!/bin/sh\nexit 0\n")
	call(t, b, "games.launch", map[string]any{"id": id})
	require.Eventually(t, func() bool { return len(b.runner.Running()) == 0 }, 5*time.Second, 20*time.Millisecond)
	time.Sleep(300 * time.Millisecond)
	backups, err := b.saves.List(id)
	require.NoError(t, err)
	assert.Empty(t, backups)
}

func TestSavesOfLauncherGamesAreNotLookedFor(t *testing.T) {
	b := startBackend(t)
	game, err := b.library.Add("l1", library.Game{Name: "Elsewhere", Launcher: "lutris:1"})
	require.NoError(t, err)
	_, failure := request(t, b, "saves.find", map[string]any{"id": game.ID})
	assert.NotEmpty(t, failure)
}

func TestSavesKeptBeforeThePrefixIsDeleted(t *testing.T) {
	b := startBackend(t)
	exe := filepath.Join(t.TempDir(), "Prefixed.exe")
	require.NoError(t, os.WriteFile(exe, []byte("MZ"), 0o644))
	id := call(t, b, "games.save", map[string]any{"game": map[string]any{"name": "Prefixed", "exec": exe, "platform": "windows"}})["id"].(string)
	game, err := b.library.Get(id)
	require.NoError(t, err)
	save := filepath.Join(game.Prefix, "drive_c", "users", "steamuser", "AppData", "Roaming", "Prefixed", "save.dat")
	require.NoError(t, os.MkdirAll(filepath.Dir(save), 0o755))
	require.NoError(t, os.WriteFile(save, []byte("hours of play"), 0o644))
	require.NoError(t, os.WriteFile(filepath.Join(game.Prefix, "system.reg"), nil, 0o644))

	call(t, b, "games.remove", map[string]any{"id": id, "deletePrefix": true})
	assert.NoDirExists(t, game.Prefix)
	backups, err := b.saves.List(id)
	require.NoError(t, err)
	require.Len(t, backups, 1)
	assert.Equal(t, 1, backups[0].Files)
	assert.Equal(t, saves.KindPrefix, backups[0].Kind)
}

func TestPrefixDeletedWithoutTheGame(t *testing.T) {
	b := startBackend(t)
	exe, prefix := filepath.Join(t.TempDir(), "Kept.exe"), filepath.Join(t.TempDir(), "lutris-prefix")
	require.NoError(t, os.WriteFile(exe, []byte("MZ"), 0o644))
	save := filepath.Join(prefix, "drive_c", "users", "steamuser", "AppData", "Roaming", "Kept", "save.dat")
	require.NoError(t, os.MkdirAll(filepath.Dir(save), 0o755))
	require.NoError(t, os.WriteFile(save, []byte("level 9"), 0o644))
	require.NoError(t, os.WriteFile(filepath.Join(prefix, "system.reg"), nil, 0o644))
	id := call(t, b, "games.save", map[string]any{"game": map[string]any{"name": "Kept", "exec": exe, "platform": "windows", "prefix": prefix}})["id"].(string)

	call(t, b, "games.deletePrefix", map[string]any{"id": id, "backUp": false})
	assert.NoDirExists(t, prefix)
	assert.FileExists(t, exe)
	backups, err := b.saves.List(id)
	require.NoError(t, err)
	assert.Empty(t, backups, "not backed up when asked not to")
	game, err := b.library.Get(id)
	require.NoError(t, err)
	assert.Equal(t, prefix, game.Prefix, "the next start makes it again")
}

func TestReadOnlyPrefixDeletedWhole(t *testing.T) {
	b := startBackend(t)
	exe, prefix := filepath.Join(t.TempDir(), "Game.exe"), filepath.Join(t.TempDir(), "prefix")
	require.NoError(t, os.WriteFile(exe, []byte("MZ"), 0o644))
	locked := filepath.Join(prefix, "drive_c", "GOG Games", "Game")
	require.NoError(t, os.MkdirAll(locked, 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(locked, "data.bin"), nil, 0o444))
	require.NoError(t, os.WriteFile(filepath.Join(prefix, "system.reg"), nil, 0o644))
	require.NoError(t, os.Chmod(locked, 0o555))
	require.NoError(t, os.Chmod(filepath.Dir(locked), 0o500))
	id := call(t, b, "games.save", map[string]any{"game": map[string]any{"name": "Game", "exec": exe, "platform": "windows", "prefix": prefix}})["id"].(string)

	call(t, b, "games.deletePrefix", map[string]any{"id": id, "backUp": false})
	assert.NoDirExists(t, prefix, "nothing of it is left to be taken for a new prefix")
}
