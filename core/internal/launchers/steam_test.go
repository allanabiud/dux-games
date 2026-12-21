package launchers

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/allanabiud/dux-games/core/internal/library"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func addApp(t *testing.T, steamapps, id, name, flags, extra string) string {
	t.Helper()
	write(t, filepath.Join(steamapps, "appmanifest_"+id+".acf"), `"AppState"
{
	"appid"		"`+id+`"
	"name"		"`+name+`"
	"StateFlags"		"`+flags+`"
	"installdir"		"`+id+` files"
	`+extra+`
}
`)
	dir := filepath.Join(steamapps, "common", id+" files")
	require.NoError(t, os.MkdirAll(dir, 0o755))
	return dir
}

func TestSteamGames(t *testing.T) {
	home := newHome(t)
	root, drive := filepath.Join(home, ".local/share/Steam"), filepath.Join(home, "drive")
	apps := filepath.Join(root, "steamapps")
	addApp(t, apps, "10", `The \"Best\" Game`, "4", "")
	addApp(t, apps, "20", "Half downloaded", "1026", "")
	addApp(t, apps, "228980", "Steamworks Common Redistributables", "4", "")
	write(t, filepath.Join(addApp(t, apps, "30", "Proton 11.0", "4", ""), "toolmanifest.vdf"), "")
	require.NoError(t, os.RemoveAll(addApp(t, apps, "40", "Files are gone", "4", "")))
	addApp(t, filepath.Join(drive, "steamapps"), "50", "A Windows one", "6", `"UserConfig" { "platform_override_dest" "linux" "platform_override_source" "windows" }`)
	write(t, filepath.Join(apps, "appmanifest_60.acf"), `"AppState" { "appid"`)
	write(t, filepath.Join(apps, "libraryfolders.vdf"), `"libraryfolders"
{
	"0" { "path" "`+root+`" "apps" { "10" "123" } }
	"1" { "path" "`+drive+`" }
	"2" "/not/connected"
}`)
	account := func(id, minutes string) {
		write(t, filepath.Join(root, "userdata", id, "config/localconfig.vdf"), `"UserLocalConfigStore" { "Software" { "Valve" { "Steam" { "apps"
			{ "10" { "LastPlayed" "1700000000" "playtime" "`+minutes+`" } "7" { "cloud" { "a" "b" } } } } } } }`)
	}
	account("1", "90")
	account("2", "30")
	cover := write(t, filepath.Join(root, "appcache/librarycache/10/library_600x900.jpg"), "x")
	logo := write(t, filepath.Join(root, "appcache/librarycache/10/0a1b/logo.png"), "x")
	// The usual link to the same installation.
	require.NoError(t, os.MkdirAll(filepath.Join(home, ".steam"), 0o755))
	require.NoError(t, os.Symlink(root, filepath.Join(home, ".steam/steam")))

	sources := Sources()
	require.Len(t, sources, 1)
	assert.Equal(t, Source{Kind: Steam, Path: root, Games: []library.Game{
		{Name: "A Windows one", Launcher: "steam:50", Platform: library.Windows},
		{Name: `The "Best" Game`, Launcher: "steam:10", Playtime: 5400, LastPlayed: 1700000000, Icon: cover},
	}}, sources[0])
	assert.Equal(t, map[string]string{"grid": cover, "logo": logo}, Artwork("steam:10"))
	assert.Empty(t, Artwork("steam:50"))
	assert.Empty(t, Artwork("steam:../10"))
	assert.Empty(t, Artwork("lutris:10"))
}

func TestSteamStarts(t *testing.T) {
	home := newHome(t)
	addApp(t, filepath.Join(home, ".var/app/com.valvesoftware.Steam/.local/share/Steam/steamapps"), "10", "Game", "4", "")
	t.Setenv("PATH", filepath.Join(home, "bin"))
	_, err := Through("steam:10")
	require.ErrorContains(t, err, "install Steam")
	write(t, filepath.Join(home, "bin/flatpak"), "#!/bin/sh\n")
	start, err := Through("steam:10")
	require.NoError(t, err)
	assert.Equal(t, []string{"flatpak", "run", "com.valvesoftware.Steam", "steam://rungameid/10"}, start.Command)
	assert.Regexp(t, start.Process, "/x/reaper SteamLaunch AppId=10 -- /x/game")
	assert.NotRegexp(t, start.Process, "/x/reaper SteamLaunch AppId=100 -- /x/game")
	assert.NotRegexp(t, start.Process, "dgames follow-game "+start.Process)
	_, err = Through("steam:11")
	require.ErrorIs(t, err, errGone)
}

func TestVDF(t *testing.T) {
	read := func(content string) (vdf, error) {
		return readVDF(write(t, filepath.Join(t.TempDir(), "a.vdf"), content))
	}
	file, err := read("// comment\n\"Top\"\n{\n plain 1 \"Path\" \"C:\\\\Games\\n\" // more\n \"in\" { \"KEY\" \"\" } }\n")
	require.NoError(t, err)
	assert.Equal(t, vdf{"top": vdf{"plain": "1", "path": "C:\\Games\n", "in": vdf{"key": ""}}}, file)
	assert.Empty(t, file.block("top", "missing", "deeper").text("x"))
	for _, broken := range []string{`"a"`, `"a" {`, `"a" { "b" }`, `}`, `"a" "b`, `{ }`} {
		_, err := read(broken)
		require.ErrorIs(t, err, errVDF, broken)
	}
}
