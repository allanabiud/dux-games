package backend

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/allanabiud/dux-games/core/internal/compat"
	"github.com/allanabiud/dux-games/core/internal/runner"
	"github.com/allanabiud/dux-games/core/internal/sgdb"
	"github.com/duxlabs-dev/dux-go/ipc"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const pngBytes = "\x89PNG\r\n\x1a\n0000"

func TestMain(m *testing.M) {
	runner.MaybeFollowAndExit()
	compat.MaybeCheckVulkanAndExit()
	os.Exit(m.Run())
}

func startBackend(t *testing.T) *Backend {
	t.Helper()
	home := t.TempDir()
	for _, name := range []string{"XDG_RUNTIME_DIR", "XDG_DATA_HOME", "XDG_STATE_HOME", "XDG_CONFIG_HOME", "XDG_CACHE_HOME"} {
		t.Setenv(name, filepath.Join(home, name))
	}
	t.Setenv("HOME", home)
	t.Setenv("DBUS_SESSION_BUS_ADDRESS", "unix:path=/nonexistent")
	t.Setenv("DBUS_SYSTEM_BUS_ADDRESS", "unix:path=/nonexistent")
	// Backups made by themselves would outlive the test, so the tests that want them turn them on.
	settings := filepath.Join(home, "XDG_CONFIG_HOME", "dgames", "ui-settings.json")
	require.NoError(t, os.MkdirAll(filepath.Dir(settings), 0o755))
	require.NoError(t, os.WriteFile(settings, []byte(`{"autoBackup": false, "backUpSaves": false, "runnerUpdates": false}`), 0o644))
	b, err := Start(context.Background(), "dgames", "test")
	require.NoError(t, err)
	// With Vulkan, Wine games would download DXVK.
	b.compat.SetVulkan(false)
	b.saves.URL, b.saves.Client = saveLocations(t)
	t.Cleanup(b.Close)
	// A game's follower writes its end into the test's folders, which may only go once it is done.
	t.Cleanup(func() {
		for key := range b.runner.Running() {
			_ = b.runner.Stop(key, true)
		}
		assert.Eventually(t, func() bool { return len(b.runner.Running()) == 0 }, 5*time.Second, 10*time.Millisecond)
	})
	return b
}

func request(t *testing.T, b *Backend, method string, params map[string]any) (map[string]any, string) {
	t.Helper()
	client, err := ipc.Dial(b.SocketPath())
	require.NoError(t, err)
	defer client.Close()
	resp, err := client.Call(ipc.Request{ID: 1, Method: method, Params: params})
	require.NoError(t, err)
	if resp.Error != "" {
		return nil, resp.Error
	}
	result, ok := (*resp.Result).(map[string]any)
	require.True(t, ok)
	return result, ""
}

func call(t *testing.T, b *Backend, method string, params map[string]any) map[string]any {
	t.Helper()
	result, failure := request(t, b, method, params)
	require.Empty(t, failure)
	return result
}

func makeGame(t *testing.T, mode os.FileMode) (string, string) {
	t.Helper()
	root := t.TempDir()
	exe := filepath.Join(root, "my-game", "start.sh")
	require.NoError(t, os.MkdirAll(filepath.Dir(exe), 0o755))
	require.NoError(t, os.WriteFile(exe, []byte("#!/bin/sh\nexec sleep 60\n"), mode))
	return root, exe
}

func TestScanSeveralFolders(t *testing.T) {
	b := startBackend(t)
	first, firstExe := makeGame(t, 0o755)
	second, secondExe := makeGame(t, 0o755)
	missing := filepath.Join(t.TempDir(), "unplugged")

	result := call(t, b, "import.scan", map[string]any{"folders": []string{first, missing, second, first + "/", "games"}})
	sources := result["sources"].([]any)
	require.Len(t, sources, 4)
	for i, path := range []string{first, missing, second, "games"} {
		source := sources[i].(map[string]any)
		readable := i == 0 || i == 2
		assert.Equal(t, "folder", source["kind"])
		assert.Equal(t, path, source["path"])
		assert.Equal(t, readable, source["error"] == "")
		assert.Equal(t, readable, source["new"] == 1.0)
	}
	found := result["found"].([]any)
	require.Len(t, found, 2)
	assert.Equal(t, firstExe, found[0].(map[string]any)["exec"])
	assert.Equal(t, secondExe, found[1].(map[string]any)["exec"])

	nested := call(t, b, "import.scan", map[string]any{"folders": []string{first, filepath.Dir(firstExe)}})
	assert.Len(t, nested["found"], 1)
}

func TestScanImportLaunchStop(t *testing.T) {
	b := startBackend(t)
	root, _ := makeGame(t, 0o644)

	found := call(t, b, "import.scan", map[string]any{"folders": []string{root}})["found"].([]any)
	require.Len(t, found, 1)
	assert.EqualValues(t, 1, call(t, b, "games.import", map[string]any{"games": found})["added"])
	again := call(t, b, "import.scan", map[string]any{"folders": []string{root}})
	assert.Empty(t, again["found"])
	assert.EqualValues(t, 1, again["sources"].([]any)[0].(map[string]any)["known"])

	id := b.library.List()[0].ID
	assert.Equal(t, true, call(t, b, "games.launch", map[string]any{"id": id})["needsExecutable"])
	call(t, b, "games.launch", map[string]any{"id": id, "makeExecutable": true})
	assert.Contains(t, call(t, b, "games.list", nil)["running"], id)
	_, failure := request(t, b, "games.remove", map[string]any{"id": id})
	assert.NotEmpty(t, failure)

	quit := make(chan struct{})
	b.quit = func() { close(quit) }
	assert.Equal(t, true, call(t, b, "ui.close", nil)["staying"])
	call(t, b, "games.stop", map[string]any{"id": id})
	select {
	case <-quit:
	case <-time.After(10 * time.Second):
		t.Fatal("the backend stayed after the last game ended")
	}
	assert.NotZero(t, b.library.List()[0].LastPlayed)
}

func fakeSteamGridDB(t *testing.T) *httptest.Server {
	t.Helper()
	mux := http.NewServeMux()
	var server *httptest.Server
	mux.HandleFunc("/api/", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer good" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		if r.URL.Path == "/api/search/autocomplete/My Game" {
			_, _ = w.Write([]byte(`{"success":true,"data":[{"id":1,"name":"My Game 2"},{"id":7,"name":"My Game"}]}`))
			return
		}
		if filepath.Base(r.URL.Path) != "7" {
			_, _ = w.Write([]byte(`{"success":true,"data":[]}`))
			return
		}
		_, _ = w.Write([]byte(`{"success":true,"data":[{"id":3,"url":"` + server.URL + `/image.png"}]}`))
	})
	mux.HandleFunc("/image.png", func(w http.ResponseWriter, r *http.Request) {
		assert.Empty(t, r.Header.Get("Authorization"))
		_, _ = w.Write([]byte(pngBytes))
	})
	server = httptest.NewServer(mux)
	t.Cleanup(server.Close)
	return server
}

func TestArtworkIsFetchedForAddedGames(t *testing.T) {
	b := startBackend(t)
	server := fakeSteamGridDB(t)
	client := b.art.api()
	client.Base = server.URL + "/api"
	client.AllowHost = func(host string) bool { return host == "127.0.0.1" }

	_, failure := request(t, b, "art.setKey", map[string]any{"key": "bad"})
	assert.Equal(t, sgdb.ErrBadKey.Error(), failure)
	assert.NoFileExists(t, b.art.keyPath)
	call(t, b, "art.setKey", map[string]any{"key": " good "})
	info, err := os.Stat(b.art.keyPath)
	require.NoError(t, err)
	assert.Equal(t, os.FileMode(0o600), info.Mode().Perm())

	_, exe := makeGame(t, 0o755)
	call(t, b, "games.save", map[string]any{"game": map[string]any{"name": "My Game", "exec": exe}})
	require.Eventually(t, func() bool { return b.art.status()["busy"] == false && len(b.library.List()[0].Art) == 4 }, 5*time.Second, 20*time.Millisecond)
	game := b.library.List()[0]
	assert.Equal(t, 7, game.SgdbID)
	assert.FileExists(t, game.Art["hero"])
}

func TestPickedArtworkIsSavedWithTheGame(t *testing.T) {
	b := startBackend(t)
	server := fakeSteamGridDB(t)
	client := b.art.api()
	client.Base = server.URL + "/api"
	client.AllowHost = func(host string) bool { return host == "127.0.0.1" }
	call(t, b, "art.setKey", map[string]any{"key": "good"})

	suggested := call(t, b, "art.suggest", map[string]any{"name": "My Game"})
	assert.EqualValues(t, 7, suggested["sgdbId"])
	assert.Len(t, suggested["art"], 4)
	assert.Empty(t, call(t, b, "art.suggest", map[string]any{"name": "Unknown"})["art"])
	assert.Len(t, call(t, b, "art.suggest", map[string]any{"name": "Unknown", "sgdbId": 7})["art"], 4)

	idle := func() bool { return b.art.status()["busy"] == false }
	_, exe := makeGame(t, 0o755)
	call(t, b, "games.save", map[string]any{
		"game": map[string]any{"name": "Another name", "exec": exe}, "sgdbId": 7,
		"art": map[string]any{"grid": server.URL + "/image.png", "logo": ""},
	})
	require.Eventually(t, func() bool { return idle() && len(b.library.List()[0].Art) == 3 }, 5*time.Second, 20*time.Millisecond)
	game := b.library.List()[0]
	assert.NotContains(t, game.Art, "logo")
	assert.Equal(t, 7, game.SgdbID)

	_, failure := request(t, b, "games.save", map[string]any{"game": map[string]any{"name": "Bad", "exec": exe}, "art": map[string]any{"../x": "y"}})
	assert.NotEmpty(t, failure)
	call(t, b, "games.save", map[string]any{
		"game": map[string]any{"id": game.ID, "name": "Another name", "exec": exe}, "art": map[string]any{"icon": ""},
	})
	assert.NotContains(t, b.library.List()[0].Art, "icon")
	assert.Contains(t, b.library.List()[0].Art, "grid")
}

func TestDownloadsStayOnSteamGridDB(t *testing.T) {
	_, _, err := sgdb.New("key").Download(context.Background(), "https://steamgriddb.com.example.net/a.png")
	assert.ErrorContains(t, err, "refusing")
}

func TestWindowsGameRunsThroughWineInItsPrefix(t *testing.T) {
	b := startBackend(t)
	bin := t.TempDir()
	script := "#!/bin/sh\necho \"$1|$2\" > \"$WINEPREFIX/started\"\nexec /bin/sleep 60\n"
	require.NoError(t, os.WriteFile(filepath.Join(bin, "wine"), []byte(script), 0o755))
	t.Setenv("PATH", bin)
	exe := filepath.Join(t.TempDir(), "Game.exe")
	require.NoError(t, os.WriteFile(exe, []byte("MZ"), 0o644))

	assert.Equal(t, "wine", call(t, b, "runners.list", nil)["default"])

	id := call(t, b, "games.save", map[string]any{"game": map[string]any{"name": "Game", "exec": exe, "args": "-w", "platform": "windows"}})["id"].(string)
	game, err := b.library.Get(id)
	require.NoError(t, err)
	assert.Empty(t, call(t, b, "games.launch", map[string]any{"id": id})["needsExecutable"])
	started := filepath.Join(game.Prefix, "started")
	require.Eventually(t, func() bool {
		data, _ := os.ReadFile(started)
		return string(data) == exe+"|-w\n"
	}, 5*time.Second, 20*time.Millisecond)
	require.NoError(t, os.WriteFile(filepath.Join(game.Prefix, "system.reg"), nil, 0o644))

	listed := call(t, b, "games.list", nil)["games"].([]any)[0].(map[string]any)
	assert.Equal(t, "Game", listed["name"])
	assert.Equal(t, true, listed["hasPrefix"])

	_, failure := request(t, b, "games.remove", map[string]any{"id": id, "deletePrefix": true})
	assert.Contains(t, failure, "running")
	call(t, b, "games.stop", map[string]any{"id": id})
	require.Eventually(t, func() bool { return len(b.runner.Running()) == 0 }, 5*time.Second, 20*time.Millisecond)
	call(t, b, "games.remove", map[string]any{"id": id, "deletePrefix": true})
	assert.NoDirExists(t, game.Prefix)
	assert.FileExists(t, exe)
}

func TestLinuxGameRunsInTheSteamRuntime(t *testing.T) {
	b := startBackend(t)
	bin, out := t.TempDir(), filepath.Join(t.TempDir(), "out")
	script := "#!/bin/sh\necho \"$UMU_NO_PROTON|$PROTONPATH|$*\" > '" + out + "'\nexec /bin/sleep 60\n"
	require.NoError(t, os.WriteFile(filepath.Join(bin, "umu-run"), []byte(script), 0o755))
	t.Setenv("PATH", bin+":/usr/bin:/bin")
	_, exe := makeGame(t, 0o755)

	id := call(t, b, "games.save", map[string]any{"game": map[string]any{"name": "Game", "exec": exe, "args": "-w", "steamRuntime": true}})["id"]
	assert.True(t, b.library.List()[0].SteamRuntime)
	call(t, b, "games.launch", map[string]any{"id": id})
	require.Eventually(t, func() bool {
		data, _ := os.ReadFile(out)
		return string(data) == "1|umu-sniper|"+exe+" -w\n"
	}, 5*time.Second, 20*time.Millisecond)
	call(t, b, "games.stop", map[string]any{"id": id})
	require.Eventually(t, func() bool { return len(b.runner.Running()) == 0 }, 5*time.Second, 20*time.Millisecond)
}

func TestOnlyAWinePrefixIsDeleted(t *testing.T) {
	b := startBackend(t)
	exe, prefix := filepath.Join(t.TempDir(), "Game.exe"), t.TempDir()
	require.NoError(t, os.WriteFile(exe, []byte("MZ"), 0o644))
	id := call(t, b, "games.save", map[string]any{"game": map[string]any{"name": "Game", "exec": exe, "platform": "windows", "prefix": prefix}})["id"]
	_, failure := request(t, b, "games.remove", map[string]any{"id": id, "deletePrefix": true})
	assert.Contains(t, failure, "no Windows prefix")
	assert.Len(t, b.library.List(), 1)
	call(t, b, "games.remove", map[string]any{"id": id})
	assert.DirExists(t, prefix)
}

func TestToolsStartInFrontOfTheGame(t *testing.T) {
	b := startBackend(t)
	bin, out := t.TempDir(), filepath.Join(t.TempDir(), "out")
	require.NoError(t, os.WriteFile(filepath.Join(bin, "mangohud"), []byte("#!/bin/sh\necho \"$*\" > '"+out+"'\nexec \"$@\"\n"), 0o755))
	t.Setenv("PATH", bin+":/usr/bin:/bin")
	_, exe := makeGame(t, 0o644)
	id := call(t, b, "games.save", map[string]any{"game": map[string]any{"name": "Game", "exec": exe, "args": "-w", "tools": []string{"mangohud"}}})["id"]
	assert.Equal(t, true, call(t, b, "games.launch", map[string]any{"id": id})["needsExecutable"])
	call(t, b, "games.launch", map[string]any{"id": id, "makeExecutable": true})
	require.Eventually(t, func() bool {
		data, _ := os.ReadFile(out)
		return string(data) == exe+" -w\n"
	}, 5*time.Second, 20*time.Millisecond)
	call(t, b, "games.stop", map[string]any{"id": id})
	require.Eventually(t, func() bool { return len(b.runner.Running()) == 0 }, 5*time.Second, 20*time.Millisecond)
}

func TestUpdatedRunnerTakesOverItsGames(t *testing.T) {
	b := startBackend(t)
	old, updated := filepath.Join(t.TempDir(), "GE-Proton9-0"), filepath.Join(t.TempDir(), "GE-Proton9-1")
	exe := filepath.Join(t.TempDir(), "Game.exe")
	require.NoError(t, os.WriteFile(exe, []byte("MZ"), 0o644))
	call(t, b, "games.save", map[string]any{"game": map[string]any{"name": "Game", "exec": exe, "platform": "windows", "runner": old}})
	require.NoError(t, os.MkdirAll(old, 0o755))

	b.replaceRunner(old, updated)
	assert.Equal(t, updated, b.library.List()[0].Runner)
	assert.DirExists(t, old, "only builds downloaded here are removed")
}

func TestDropped(t *testing.T) {
	b := startBackend(t)
	root, exe := makeGame(t, 0o755)
	write := func(name, content string) string {
		path := filepath.Join(root, name)
		require.NoError(t, os.WriteFile(path, []byte(content), 0o644))
		return path
	}
	cases := map[string][2]string{
		root:                                  {"folder", ""},
		exe:                                   {"game", ""},
		write("Game.exe", "MZ"):               {"game", "windows"},
		write("setup_game.exe", "MZ"):         {"installer", "windows"},
		write("Tool.exe", "MZ Inno Setup"):    {"installer", "windows"},
		write("game.msi", "msi"):              {"installer", "windows"},
		write("install-game.sh", "#!/bin/sh"): {"installer", ""},
	}
	for path, want := range cases {
		result := call(t, b, "files.dropped", map[string]any{"path": path})
		assert.Equal(t, want[0], result["kind"], path)
		assert.Equal(t, want[1], result["platform"], path)
	}
	_, failure := request(t, b, "files.dropped", map[string]any{"path": filepath.Join(root, "gone")})
	assert.NotEmpty(t, failure)
}
