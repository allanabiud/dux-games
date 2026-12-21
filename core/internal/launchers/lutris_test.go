package launchers

import (
	"database/sql"
	"os"
	"path/filepath"
	"testing"

	"github.com/allanabiud/dux-games/core/internal/library"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func write(t *testing.T, path, content string) string {
	t.Helper()
	require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o755))
	require.NoError(t, os.WriteFile(path, []byte(content), 0o755))
	return path
}

// newHome keeps the launchers of whoever runs the tests out of them.
func newHome(t *testing.T) string {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_DATA_HOME", "")
	t.Setenv("XDG_CONFIG_HOME", "")
	return home
}

func makeLutris(t *testing.T, data string, rows ...string) {
	t.Helper()
	require.NoError(t, os.MkdirAll(data, 0o755))
	db, err := sql.Open("sqlite", filepath.Join(data, "pga.db"))
	require.NoError(t, err)
	defer db.Close()
	_, err = db.Exec(`CREATE TABLE games (id INTEGER PRIMARY KEY, name TEXT, slug TEXT, runner TEXT, directory TEXT, configpath TEXT, playtime REAL, lastplayed INTEGER, installed INTEGER)`)
	require.NoError(t, err)
	for _, row := range rows {
		_, err = db.Exec("INSERT INTO games VALUES (" + row + ")")
		require.NoError(t, err)
	}
}

func TestLutrisGames(t *testing.T) {
	home := newHome(t)
	data := filepath.Join(home, ".local/share/lutris")
	makeLutris(t, data,
		`1, 'Native', 'game', 'linux', NULL, 'native-1', 1.5, 1700000000, 1`,
		`2, 'Windows', 'game', 'wine', '`+home+`/Games/win', 'windows-2', NULL, NULL, 1`,
		`3, 'Console', 'game', 'mednafen', '', 'console-3', 0, 0, 1`,
		`4, 'Gone', 'game', 'linux', '', 'gone-4', 0, 0, 1`,
		`5, 'Not installed', 'game', 'linux', '', '', 3, 0, 0`,
		`6, 'On Steam', 'game', 'steam', '', '', 0, 0, 1`,
		`7, 'No prefix', 'game', 'wine', '', 'noprefix-7', 0, 0, 1`,
	)
	native := write(t, filepath.Join(home, "Games/native/start.sh"), "#!/bin/sh\n")
	windows := write(t, filepath.Join(home, "Games/win/drive_c/Game/game.exe"), "")
	loose := write(t, filepath.Join(home, "Games/loose/game.exe"), "")
	write(t, data+"/system.yml", "system:\n  env:\n    EVERYWHERE: 1\n    OVER: all\n")
	write(t, data+"/runners/wine.yml", "wine:\n  version: GE-Proton11-1\n  overrides:\n    d3d9: native\n")
	write(t, data+"/games/native-1.yml", "game:\n  exe: ~/Games/native/start.sh\n  args: --skip \"intro video\"\nsystem:\n  prefix_command: nice -n 5\n  mangohud: true\n  gamescope: true\n  gamescope_output_res: 1920x1080\n  env:\n    OVER: game\n")
	write(t, data+"/games/windows-2.yml", "game:\n  exe: drive_c/Game/game.exe\nwine:\n  overrides:\n    dinput8: n,b\n    winmm: disabled\n    bad name: n\n")
	write(t, data+"/games/console-3.yml", "game:\n  main_file: /roms/a.bin\n")
	write(t, data+"/games/gone-4.yml", "game:\n  exe: /nowhere/start.sh\n")
	write(t, data+"/games/noprefix-7.yml", "game:\n  exe: "+loose+"\n")

	icon := write(t, data+"/coverart/game.jpg", "")

	sources := Sources()
	require.Len(t, sources, 1)
	require.NoError(t, sources[0].Err)
	assert.Equal(t, []library.Game{
		{Name: "Console", Icon: icon, Launcher: "lutris:3"},
		{
			Name: "Native", Icon: icon, Exec: native, Args: `--skip "intro video"`, Dir: filepath.Dir(native), Playtime: 5400, LastPlayed: 1700000000,
			Env: map[string]string{"EVERYWHERE": "1", "OVER": "game"}, Wrapper: "nice -n 5",
			Tools: []string{library.MangoHud, library.Gamescope}, Gamescope: "-W 1920 -H 1080",
		},
		{Name: "No prefix", Icon: icon, Launcher: "lutris:7"},
		{
			Name: "Windows", Icon: icon, Exec: windows, Dir: filepath.Dir(windows), Platform: library.Windows, Prefix: filepath.Join(home, "Games/win"),
			Runner: "GE-Proton11-1", Env: map[string]string{"EVERYWHERE": "1", "OVER": "all"},
			Dlls: map[string]string{"dinput8": "n,b", "winmm": ""},
		},
	}, sources[0].Games)
}

func TestLutrisFromFlathub(t *testing.T) {
	home := newHome(t)
	app := filepath.Join(home, ".var/app/net.lutris.Lutris")
	makeLutris(t, app+"/data/lutris", `9, 'Mine (2)', 'game', 'linux', '', 'mine-9', 0, 0, 1`)
	exe := write(t, filepath.Join(home, "mine"), "")
	write(t, app+"/config/lutris/games/mine-9.yml", "game:\n  exe: "+exe+"\n")
	bin := t.TempDir()
	write(t, bin+"/flatpak", "#!/bin/sh\n")
	t.Setenv("PATH", bin)

	require.Len(t, Sources(), 1)
	assert.Equal(t, exe, Sources()[0].Games[0].Exec)
	start, err := Through("lutris:9")
	require.NoError(t, err)
	assert.Equal(t, []string{"flatpak", "run", "net.lutris.Lutris", "lutris:rungameid/9"}, start.Command)
	assert.Regexp(t, start.Process, "lutris-wrapper: Mine (2)")
	assert.Regexp(t, start.Process, "python3 /usr/share/lutris/bin/lutris-wrapper Mine (2) 0 0 mine")
	_, err = Through("lutris:10")
	assert.ErrorIs(t, err, errGone)
}

func TestNoLaunchers(t *testing.T) {
	newHome(t)
	assert.Empty(t, Sources())
	_, err := Through("lutris:1")
	assert.Error(t, err)
}
