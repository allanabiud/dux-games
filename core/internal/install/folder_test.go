package install

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/allanabiud/dux-games/core/internal/scan"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestWindowsGames(t *testing.T) {
	root := t.TempDir()
	for name, body := range map[string]string{
		"some-game-win/Some Game.exe":            "MZ",
		"some-game-win/UnityCrashHandler64.exe":  "MZ",
		"some-game-win/start.bat":                "",
		"both/Both.exe":                          "MZ",
		"both/Both":                              "\x7fELF",
		"installers/setup_x.exe":                 "MZ",
		"installers/x_1.2.exe":                   "MZ Inno Setup",
		"prefix/drive_c/game/Game.exe":           "MZ",
		"notes/readme.txt":                       "",
		"loose.exe":                              "MZ",
		"old/DOSBOX/dosbox.exe":                  "MZ",
		"old/goggame-1.info":                     `{"name": "The Old Game", "playTasks": [{"type": "FileTask", "isPrimary": true, "path": "DOSBOX\\dosbox.exe", "workingDir": "DOSBOX", "arguments": "-conf \"..\\old.conf\""}]}`,
		"old/Tool.exe":                           "MZ",
		"Unreal/Unreal.exe":                      "MZ",
		"Unreal/Game/Binaries/Win64/Unreal2.exe": "MZ",
	} {
		put(t, filepath.Join(root, name), []byte(body))
	}
	require.NoError(t, os.Chmod(filepath.Join(root, "both/Both"), 0o755))
	outside := put(t, filepath.Join(t.TempDir(), "Linked.exe"), []byte("MZ"))
	require.NoError(t, os.Symlink(filepath.Dir(outside), filepath.Join(root, "linked")))

	linux, err := scan.Folder(root)
	require.NoError(t, err)
	require.Len(t, linux, 1)
	got := map[string]scan.Found{}
	for _, game := range WindowsGames(root, linux) {
		assert.Equal(t, "windows", game.Platform)
		assert.Equal(t, game.Exec, game.Alternatives[0])
		got[game.Name] = game
	}
	require.Len(t, got, 4)
	assert.Equal(t, []string{filepath.Join(root, "some-game-win/Some Game.exe")}, got["Some Game"].Alternatives)
	assert.Equal(t, filepath.Join(root, "linked/Linked.exe"), got["Linked"].Exec)
	assert.Equal(t, filepath.Join(root, "Unreal/Unreal.exe"), got["Unreal"].Exec)
	old := got["The Old Game"]
	assert.Equal(t, filepath.Join(root, "old/DOSBOX/dosbox.exe"), old.Exec)
	assert.Equal(t, filepath.Join(root, "old/DOSBOX"), old.WorkDir)
	assert.Equal(t, `-conf "..\\old.conf"`, old.Args)
}

func TestWindowsGamesAcceptsAGameItself(t *testing.T) {
	root := filepath.Join(t.TempDir(), "balatro-win")
	exe := put(t, filepath.Join(root, "Balatro.exe"), []byte("MZ"))
	put(t, filepath.Join(root, "love.dll"), nil)
	put(t, filepath.Join(root, "tools/Other.exe"), []byte("MZ"))
	found := WindowsGames(root, nil)
	require.Len(t, found, 1)
	assert.Equal(t, "Balatro", found[0].Name)
	assert.Equal(t, exe, found[0].Exec)

	assert.Empty(t, WindowsGames(root, []scan.Found{{Dir: root, Exec: filepath.Join(root, "start.sh")}}))
}
