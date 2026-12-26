package backend

import (
	"database/sql"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestImportFromLutris(t *testing.T) {
	b := startBackend(t)
	root, exe := makeGame(t, 0o755)
	data := filepath.Join(os.Getenv("XDG_DATA_HOME"), "lutris")
	require.NoError(t, os.MkdirAll(filepath.Join(data, "games"), 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(data, "games/mine-1.yml"), []byte("game:\n  exe: "+exe+"\n"), 0o600))
	db, err := sql.Open("sqlite", filepath.Join(data, "pga.db"))
	require.NoError(t, err)
	defer db.Close()
	_, err = db.Exec(`CREATE TABLE games (id INTEGER PRIMARY KEY, name TEXT, slug TEXT, runner TEXT, directory TEXT, configpath TEXT, playtime REAL, lastplayed INTEGER, installed INTEGER);
		INSERT INTO games VALUES (1, 'Mine', 'mine', 'linux', '', 'mine-1', 2, 1700000000, 1), (2, 'Console', '', 'mednafen', '', '', 1, 0, 1)`)
	require.NoError(t, err)

	scan := func() (map[string]any, []any) {
		result := call(t, b, "import.scan", map[string]any{"folders": []string{root}})
		return result["sources"].([]any)[0].(map[string]any), result["found"].([]any)
	}
	source, found := scan()
	assert.Equal(t, "lutris", source["kind"])
	require.Len(t, found, 2, "the folder has the same game")

	games := []any{}
	for _, item := range found {
		game := item.(map[string]any)["game"].(map[string]any)
		game["from"] = "lutris"
		games = append(games, game)
	}
	result := call(t, b, "games.import", map[string]any{"games": games})
	assert.Empty(t, result["failed"])
	console, mine := b.library.List()[0], b.library.List()[1]
	assert.Equal(t, "lutris:2", console.Launcher)
	assert.Equal(t, exe, mine.Exec)
	assert.EqualValues(t, 7200, mine.Playtime)
	assert.EqualValues(t, 1700000000, mine.LastPlayed)

	source, found = scan()
	assert.Empty(t, found)
	assert.EqualValues(t, 2, source["known"])
	assert.Zero(t, source["playtime"])

	_, err = db.Exec("UPDATE games SET playtime = 3")
	require.NoError(t, err)
	source, _ = scan()
	assert.EqualValues(t, 3600, source["playtime"], "not the one Lutris starts")
	added := call(t, b, "import.playtime", map[string]any{"kind": "lutris", "path": source["path"]})
	assert.EqualValues(t, 3600, added["added"])
	assert.EqualValues(t, 10800, b.library.List()[1].Playtime)
	assert.Zero(t, call(t, b, "import.playtime", map[string]any{"kind": "lutris", "path": source["path"]})["added"])
}

func TestImportFromSteam(t *testing.T) {
	b := startBackend(t)
	root := filepath.Join(os.Getenv("XDG_DATA_HOME"), "Steam")
	require.NoError(t, os.MkdirAll(filepath.Join(root, "steamapps/common/Game"), 0o755))
	require.NoError(t, os.MkdirAll(filepath.Join(root, "appcache/librarycache/10"), 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(root, "steamapps/appmanifest_10.acf"), []byte(`"AppState" { "appid" "10" "name" "Game" "StateFlags" "4" "installdir" "Game" "UserConfig" { "platform_override_source" "windows" } }`), 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(root, "appcache/librarycache/10/library_600x900.jpg"), []byte("\x89PNG\r\n\x1a\ncover"), 0o600))

	found := call(t, b, "import.scan", map[string]any{"folders": []string{}})["found"].([]any)
	require.Len(t, found, 1)
	game := found[0].(map[string]any)["game"].(map[string]any)
	game["from"] = "steam"
	assert.Empty(t, call(t, b, "games.import", map[string]any{"games": []any{game}})["failed"])
	saved := b.library.List()[0]
	assert.Equal(t, "steam:10", saved.Launcher)
	assert.Equal(t, "windows", saved.Platform)
	assert.Empty(t, saved.Prefix)
	copied, err := os.ReadFile(saved.Art["grid"])
	require.NoError(t, err)
	assert.Equal(t, "\x89PNG\r\n\x1a\ncover", string(copied))
	assert.Equal(t, ".png", filepath.Ext(saved.Art["grid"]))
	assert.NotContains(t, saved.Art["grid"], root)
}

func TestImportCanUseTheDefaultRunner(t *testing.T) {
	b := startBackend(t)
	exe, prefix := filepath.Join(t.TempDir(), "Game.exe"), t.TempDir()
	require.NoError(t, os.WriteFile(exe, []byte("MZ"), 0o644))
	game := func(name string) map[string]any {
		return map[string]any{"name": name, "exec": exe, "platform": "windows", "prefix": prefix, "runner": "wine-ge-8-26-x86_64"}
	}
	call(t, b, "games.import", map[string]any{"games": []any{game("Kept")}})
	call(t, b, "games.import", map[string]any{"games": []any{game("Ours")}, "ownRunner": true})
	runners := map[string]string{}
	for _, g := range b.library.List() {
		runners[g.Name] = g.Runner
	}
	assert.Equal(t, map[string]string{"Kept": "wine-ge-8-26-x86_64", "Ours": ""}, runners)
}
