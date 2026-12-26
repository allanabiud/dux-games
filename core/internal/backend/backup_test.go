package backend

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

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
	file := call(t, b, "backup.create", map[string]any{"saves": false})["path"].(string)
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
	file := call(t, b, "backup.create", map[string]any{"saves": false})["path"].(string)
	call(t, b, "games.launch", map[string]any{"id": b.library.List()[0].ID})

	_, failure := request(t, b, "backup.restore", map[string]any{"path": file})
	assert.Equal(t, errBackupWhilePlaying.Error(), failure)
}

func TestBackupsInTheFolder(t *testing.T) {
	b := startBackend(t)
	id, save := addSaver(t, b, "#!/bin/sh\n")
	folder := filepath.Join(os.Getenv("HOME"), "Backups", "Dux Games")

	everything := call(t, b, "backup.create", nil)["path"].(string)
	assert.Equal(t, folder, filepath.Dir(everything))
	assert.True(t, strings.HasSuffix(everything, "-everything.zip"))
	backups, err := b.saves.List(id)
	require.NoError(t, err)
	assert.Len(t, backups, 1, "the saves of now are backed up first")
	time.Sleep(time.Second)
	savesOnly := call(t, b, "backup.create", map[string]any{"app": false})["path"].(string)

	listed := call(t, b, "backup.list", nil)
	assert.Equal(t, folder, listed["folder"])
	files := listed["backups"].([]any)
	require.Len(t, files, 2)
	newest := files[0].(map[string]any)
	assert.Equal(t, filepath.Base(savesOnly), newest["name"])
	assert.Equal(t, false, newest["app"])
	assert.Equal(t, true, newest["saves"])

	// Saves come back while a game runs, and the game is offered to have its newest put back.
	require.NoError(t, os.RemoveAll(filepath.Join(b.dirs.Data, "saves")))
	require.NoError(t, os.WriteFile(save, []byte("level 0"), 0o644))
	_, other := makeGame(t, 0o755)
	otherID := call(t, b, "games.save", map[string]any{"game": map[string]any{"name": "Other", "exec": other}})["id"].(string)
	call(t, b, "games.launch", map[string]any{"id": otherID})
	restored := call(t, b, "backup.restore", map[string]any{"path": savesOnly})
	saved := restored["saved"].([]any)
	require.Len(t, saved, 1)
	brought := saved[0].(map[string]any)
	assert.Equal(t, id, brought["id"])
	assert.EqualValues(t, 1, call(t, b, "saves.putBack", map[string]any{"backups": saved})["restored"])
	data, err := os.ReadFile(save)
	require.NoError(t, err)
	assert.Equal(t, "level 1", string(data))
	call(t, b, "games.stop", map[string]any{"id": otherID})
	require.Eventually(t, func() bool { return len(b.runner.Running()) == 0 }, 5*time.Second, 20*time.Millisecond)

	call(t, b, "backup.delete", map[string]any{"name": filepath.Base(everything)})
	assert.Len(t, call(t, b, "backup.list", nil)["backups"], 1)
	_, failure := request(t, b, "backup.delete", map[string]any{"name": "../../.bashrc"})
	assert.NotEmpty(t, failure)
}

func TestAutomaticBackupsWhenDue(t *testing.T) {
	b := startBackend(t)
	folder := t.TempDir()
	require.NoError(t, os.WriteFile(b.settingsPath, []byte(`{"backupFolder": "`+folder+`"}`), 0o644))
	b.autoBackup()
	files, err := os.ReadDir(folder)
	require.NoError(t, err)
	require.Empty(t, files, "off unless turned on")

	require.NoError(t, os.WriteFile(b.settingsPath, []byte(`{"backupFolder": "`+folder+`", "autoBackup": true, "backupsKept": 2}`), 0o644))
	b.autoBackup()
	b.autoBackup()
	files, err = os.ReadDir(folder)
	require.NoError(t, err)
	require.Len(t, files, 1, "the second was not due yet")
	assert.Regexp(t, `^dux-games-auto-.*-everything\.zip$`, files[0].Name())
	listed := call(t, b, "backup.list", nil)
	last := listed["last"].(map[string]any)
	assert.Equal(t, filepath.Join(folder, files[0].Name()), last["file"])
	assert.Nil(t, last["error"])

	// A folder that cannot be made is told on the page.
	blocker := filepath.Join(t.TempDir(), "a-file")
	require.NoError(t, os.WriteFile(blocker, nil, 0o644))
	require.NoError(t, os.WriteFile(b.settingsPath, []byte(`{"backupFolder": "`+filepath.Join(blocker, "Backups")+`", "autoBackup": true}`), 0o644))
	b.autoBackup()
	listed = call(t, b, "backup.list", nil)
	assert.NotEmpty(t, listed["last"].(map[string]any)["error"])
	assert.NotEmpty(t, listed["folderError"])
	assert.Empty(t, listed["backups"])
	// Only what was chosen goes in.
	other := t.TempDir()
	require.NoError(t, os.WriteFile(b.settingsPath, []byte(`{"backupFolder": "`+other+`", "autoBackup": true, "autoBackupParts": "saves"}`), 0o644))
	b.autoBackup()
	made, err := os.ReadDir(other)
	require.NoError(t, err)
	require.Len(t, made, 1)
	assert.Regexp(t, `^dux-games-auto-.*-saves\.zip$`, made[0].Name())

	require.NoError(t, os.WriteFile(b.settingsPath, []byte(`{"backupFolder": "`+folder+`", "autoBackup": false}`), 0o644))
	require.NoError(t, os.Remove(filepath.Join(folder, files[0].Name())))
	b.autoBackup()
	files, err = os.ReadDir(folder)
	require.NoError(t, err)
	assert.Empty(t, files)
}

func TestSavesBackupAllAndDelete(t *testing.T) {
	b := startBackend(t)
	id, _ := addSaver(t, b, "#!/bin/sh\n")
	assert.EqualValues(t, 1, call(t, b, "saves.backupAll", nil)["made"])
	assert.EqualValues(t, 0, call(t, b, "saves.backupAll", nil)["made"])
	found := call(t, b, "saves.find", map[string]any{"id": id})
	where := found["where"].([]any)
	require.Len(t, where, 1)
	assert.EqualValues(t, 1, where[0].(map[string]any)["files"])
	file := found["backups"].([]any)[0].(map[string]any)["file"]
	call(t, b, "saves.delete", map[string]any{"id": id, "file": file})
	assert.Empty(t, call(t, b, "saves.find", map[string]any{"id": id})["backups"])
}

func TestABackupSaysWhenItEnded(t *testing.T) {
	b := startBackend(t)
	file := call(t, b, "backup.create", nil)["path"].(string)
	b.mu.Lock()
	state := b.backupNow
	b.mu.Unlock()
	assert.Equal(t, backupState{What: "everything", File: file}, state)

	call(t, b, "backup.create", map[string]any{"saves": false})
	b.mu.Lock()
	defer b.mu.Unlock()
	assert.Equal(t, file, b.backupNow.File, "one without saves is not shown")
}
