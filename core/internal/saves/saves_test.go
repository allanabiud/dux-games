package saves

import (
	"archive/zip"
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/allanabiud/dux-games/core/internal/library"
)

const sample = `---
"Celeste":
  files:
    "<base>/Saves/*.celeste":
      tags:
        - save
      when:
        - os: windows
    "<xdgData>/Celeste/Saves":
      tags:
        - save
      when:
        - os: linux
  installDir:
    Celeste: {}
  steam:
    id: 504230
Celeste Classic:
  files:
    "<winAppData>/Classic/save.dat":
      tags:
        - save
"Hollow Knight":
  files:
    "<winLocalAppDataLow>/Team Cherry/Hollow Knight/*.dat":
      tags:
        - save
    "<winLocalAppDataLow>/Team Cherry/Hollow Knight/**/*.json":
      tags:
        - config
    "<winDocuments>/ignored.txt":
      tags:
        - other
  gog:
    id: 1308320804
  registry:
    HKEY_CURRENT_USER/Software/Team Cherry/Hollow Knight:
      tags:
        - config
'It''s Quoted':
  files:
    "<home>/.quoted/save":
      tags:
        - save
Store Only:
  files:
    "<winAppData>/StoreOnly/save":
      tags:
        - save
      when:
        - store: steam
NoFiles:
  steam:
    id: 1
`

func TestFindPrefersGOGThenFolderThenTitle(t *testing.T) {
	found, err := Find(strings.NewReader(sample), []Want{
		{ID: "a", Title: Plain("Hollow Knight!"), GOG: []string{"1308320804"}},
		{ID: "b", Title: Plain("Something"), Folders: []string{"celeste", "games"}},
		{ID: "c", Title: Plain("Celeste Classic")},
		{ID: "d", Title: Plain("It's quoted")},
		{ID: "e", Title: Plain("NoFiles")},
		{ID: "f", Title: Plain("Unknown")},
	})
	require.NoError(t, err)
	assert.Equal(t, "Hollow Knight", found["a"].Name)
	assert.Equal(t, matchByGOG, found["a"].By)
	assert.NotEmpty(t, found["a"].Entry.Registry)
	assert.Equal(t, "Celeste", found["b"].Name)
	assert.Equal(t, matchByDir, found["b"].By)
	assert.Equal(t, "Celeste Classic", found["c"].Name)
	assert.Equal(t, matchByTitle, found["c"].By)
	assert.Equal(t, "It's Quoted", found["d"].Name)
	assert.NotContains(t, found, "e")
	assert.NotContains(t, found, "f")
}

func TestSearchAndNamed(t *testing.T) {
	names, err := Search(strings.NewReader(sample), "celeste", 5)
	require.NoError(t, err)
	assert.Equal(t, []string{"Celeste", "Celeste Classic"}, names)

	entry, err := Named(strings.NewReader(sample), "Celeste Classic")
	require.NoError(t, err)
	assert.Contains(t, entry.Files, "<winAppData>/Classic/save.dat")
	_, err = Named(strings.NewReader(sample), "Missing")
	assert.Error(t, err)
}

func put(t *testing.T, path, content string) {
	t.Helper()
	require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o755))
	require.NoError(t, os.WriteFile(path, []byte(content), 0o644))
}

// windowsGame lays out a GOG install inside a Proton prefix, with saves in AppData.
func windowsGame(t *testing.T) (library.Game, string) {
	t.Helper()
	prefix := filepath.Join(t.TempDir(), "pfx [1]")
	base := filepath.Join(prefix, "drive_c", "GOG Games", "Hollow Knight")
	put(t, filepath.Join(base, "goggame-1308320804.info"), "{}")
	put(t, filepath.Join(base, "bin", "hollow_knight.exe"), "MZ")
	low := filepath.Join(prefix, "drive_c", "users", "steamuser", "AppData", "LocalLow", "Team Cherry", "Hollow Knight")
	put(t, filepath.Join(low, "user1.dat"), "slot one")
	put(t, filepath.Join(low, "deep", "er", "prefs.json"), "{}")
	put(t, filepath.Join(prefix, "drive_c", "users", "steamuser", "Documents", "ignored.txt"), "no")
	return library.Game{ID: "hk", Name: "Hollow Knight", Platform: library.Windows, Prefix: prefix, Exec: filepath.Join(base, "bin", "hollow_knight.exe")}, low
}

func TestFilesInAPrefix(t *testing.T) {
	g, _ := windowsGame(t)
	game := GameOf(g)
	assert.Equal(t, []string{"1308320804"}, game.GOG)
	assert.Equal(t, "Hollow Knight", filepath.Base(game.Base))

	found, err := Find(strings.NewReader(sample), []Want{game.Want(g.ID, g.Name)})
	require.NoError(t, err)
	files := game.Files(found["hk"].Entry, game.Places("/home/me", "me"))
	var logical []string
	for _, f := range files {
		logical = append(logical, f.Logical)
	}
	assert.Equal(t, []string{
		"<winLocalAppDataLow>/Team Cherry/Hollow Knight/deep/er/prefs.json",
		"<winLocalAppDataLow>/Team Cherry/Hollow Knight/user1.dat",
	}, logical)
}

func TestFilesOfALinuxGame(t *testing.T) {
	data := t.TempDir()
	t.Setenv("XDG_DATA_HOME", data)
	put(t, filepath.Join(data, "Celeste", "Saves", "0.celeste"), "zero")
	base := filepath.Join(t.TempDir(), "Celeste")
	put(t, filepath.Join(base, "Saves", "windows-only.celeste"), "no")
	game := GameOf(library.Game{Exec: filepath.Join(base, "Celeste")})
	entry, err := Named(strings.NewReader(sample), "Celeste")
	require.NoError(t, err)

	files := game.Files(entry, game.Places("/home/me", "me"))
	require.Len(t, files, 1)
	assert.Equal(t, "<xdgData>/Celeste/Saves/0.celeste", files[0].Logical)
	assert.Equal(t, int64(4), files[0].Size)
}

func TestRulesForStoresAndTags(t *testing.T) {
	windows := Game{Windows: true}
	assert.False(t, windows.Applies(Rule{Tags: []string{"save"}, When: []When{{Store: "steam"}}}))
	assert.True(t, Game{Windows: true, GOG: []string{"1"}}.Applies(Rule{Tags: []string{"save"}, When: []When{{Store: "gog"}}}))
	assert.False(t, windows.Applies(Rule{Tags: []string{"save"}, When: []When{{OS: "linux"}}}))
	assert.False(t, windows.Applies(Rule{Tags: []string{"other"}}))
	assert.True(t, windows.Applies(Rule{Tags: []string{"config"}}))
}

func TestBackupSkipsUnchangedAndKeepsTheNewest(t *testing.T) {
	g, low := windowsGame(t)
	store := Store{Dir: t.TempDir()}
	game := GameOf(g)
	entry, err := Named(strings.NewReader(sample), "Hollow Knight")
	require.NoError(t, err)
	files := func() []File { return game.Files(entry, game.Places("/home/me", "me")) }
	at := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)

	first, made, err := store.Save(g.ID, g.Name, "Hollow Knight", KindPlay, files(), 2, at)
	require.NoError(t, err)
	assert.True(t, made)
	assert.Equal(t, 2, first.Files)

	_, made, err = store.Save(g.ID, g.Name, "Hollow Knight", KindPlay, files(), 2, at.Add(time.Minute))
	require.NoError(t, err)
	assert.False(t, made, "nothing changed")

	for i, content := range []string{"two", "three"} {
		put(t, filepath.Join(low, "user1.dat"), content)
		_, made, err = store.Save(g.ID, g.Name, "Hollow Knight", KindPlay, files(), 2, at.Add(time.Duration(i+2)*time.Minute))
		require.NoError(t, err)
		assert.True(t, made)
	}
	backups, err := store.List(g.ID)
	require.NoError(t, err)
	require.Len(t, backups, 2)
	assert.True(t, backups[0].Created.After(backups[1].Created))

	put(t, filepath.Join(low, "user1.dat"), "mine")
	_, _, err = store.Save(g.ID, g.Name, "Hollow Knight", KindYou, files(), 2, at.Add(10*time.Minute))
	require.NoError(t, err)
	for i, content := range []string{"four", "five", "six"} {
		put(t, filepath.Join(low, "user1.dat"), content)
		_, _, err = store.Save(g.ID, g.Name, "Hollow Knight", KindPlay, files(), 2, at.Add(time.Duration(i+11)*time.Minute))
		require.NoError(t, err)
	}
	backups, err = store.List(g.ID)
	require.NoError(t, err)
	kinds := []string{}
	for _, b := range backups {
		kinds = append(kinds, b.Kind)
	}
	assert.Equal(t, []string{KindPlay, KindPlay, KindYou}, kinds, "only the backups made after playing give way")

	_, _, err = store.Save(g.ID, g.Name, "", KindPlay, nil, 2, at)
	assert.ErrorIs(t, err, ErrNoSaves)
}

func TestRestoreIntoANewPrefix(t *testing.T) {
	g, low := windowsGame(t)
	store := Store{Dir: t.TempDir()}
	game := GameOf(g)
	entry, err := Named(strings.NewReader(sample), "Hollow Knight")
	require.NoError(t, err)
	backup, _, err := store.Save(g.ID, g.Name, "Hollow Knight", KindPlay, game.Files(entry, game.Places("/home/me", "me")), 5, time.Now())
	require.NoError(t, err)
	require.NoError(t, os.RemoveAll(low))

	fresh := filepath.Join(t.TempDir(), "new")
	require.NoError(t, os.MkdirAll(filepath.Join(fresh, "drive_c", "users", "steamuser"), 0o755))
	moved := Game{Windows: true, Prefix: fresh, Base: game.Base}
	n, err := store.Restore(g.ID, backup.File, moved.Places("/home/me", "me"))
	require.NoError(t, err)
	assert.Equal(t, 2, n)
	data, err := os.ReadFile(filepath.Join(fresh, "drive_c", "users", "steamuser", "AppData", "LocalLow", "Team Cherry", "Hollow Knight", "user1.dat"))
	require.NoError(t, err)
	assert.Equal(t, "slot one", string(data))

	_, err = store.Restore(g.ID, backup.File, Game{Windows: true}.Places("/home/me", "me"))
	assert.ErrorIs(t, err, ErrNoPlace)
	_, err = store.Restore(g.ID, "missing.zip", moved.Places("/home/me", "me"))
	assert.ErrorIs(t, err, ErrNoBackup)
}

func TestRestoreRefusesPathsOutOfTheirFolder(t *testing.T) {
	store := Store{Dir: t.TempDir()}
	dir := filepath.Join(store.Dir, "x")
	require.NoError(t, os.MkdirAll(dir, 0o755))
	f, err := os.Create(filepath.Join(dir, "evil.zip"))
	require.NoError(t, err)
	zw := zip.NewWriter(f)
	w, _ := zw.Create(metaName)
	_, _ = w.Write([]byte(`{"files":[{"path":"<home>/../../escape","size":1}]}`))
	w, _ = zw.Create("files/home/../../escape")
	_, _ = w.Write([]byte("x"))
	require.NoError(t, zw.Close())
	require.NoError(t, f.Close())

	home := t.TempDir()
	_, err = store.Restore("x", "evil.zip", map[string]string{"<home>": home})
	assert.Error(t, err)
	assert.NoFileExists(t, filepath.Join(filepath.Dir(filepath.Dir(home)), "escape"))
}

func TestUpdateAsksOnlyForANewerManifest(t *testing.T) {
	var asked, sent atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked.Add(1)
		if r.Header.Get("If-None-Match") == `"v1"` {
			w.WriteHeader(http.StatusNotModified)
			return
		}
		sent.Add(1)
		w.Header().Set("ETag", `"v1"`)
		_, _ = w.Write([]byte(sample))
	}))
	defer server.Close()
	path := filepath.Join(t.TempDir(), "manifest.yaml")

	changed, err := Update(context.Background(), server.Client(), server.URL, path)
	require.NoError(t, err)
	assert.True(t, changed)
	changed, err = Update(context.Background(), server.Client(), server.URL, path)
	require.NoError(t, err)
	assert.False(t, changed)
	assert.Equal(t, int32(1), asked.Load(), "a fresh copy is not checked")

	old := time.Now().Add(-2 * manifestAge)
	require.NoError(t, os.Chtimes(path, old, old))
	changed, err = Update(context.Background(), server.Client(), server.URL, path)
	require.NoError(t, err)
	assert.False(t, changed)
	assert.Equal(t, int32(1), sent.Load())
	info, err := os.Stat(path)
	require.NoError(t, err)
	assert.WithinDuration(t, time.Now(), info.ModTime(), time.Minute)
}

func TestManager(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(sample))
	}))
	defer server.Close()
	m := New(t.TempDir(), t.TempDir())
	m.URL, m.Client = server.URL, server.Client()
	g, low := windowsGame(t)
	ctx := context.Background()

	report, err := m.Find(ctx, g)
	require.NoError(t, err)
	assert.Equal(t, "Hollow Knight", report.Entry)
	assert.True(t, report.Registry)
	assert.Len(t, report.Files, 2)
	assert.False(t, report.Waiting)

	made, err := m.BackUp(ctx, g, KindYou, 5)
	require.NoError(t, err)
	assert.True(t, made)
	backups, err := m.List(g.ID)
	require.NoError(t, err)
	require.Len(t, backups, 1)

	put(t, filepath.Join(low, "user1.dat"), "lost progress")
	n, err := m.Restore(ctx, g, backups[0].File, 5)
	require.NoError(t, err)
	assert.Equal(t, 2, n)
	data, err := os.ReadFile(filepath.Join(low, "user1.dat"))
	require.NoError(t, err)
	assert.Equal(t, "slot one", string(data))
	backups, err = m.List(g.ID)
	require.NoError(t, err)
	assert.Len(t, backups, 2, "the replaced saves were backed up first")

	require.NoError(t, m.Choose(g.ID, "-"))
	report, err = m.Find(ctx, g)
	require.NoError(t, err)
	assert.Empty(t, report.Entry)
	require.NoError(t, m.Choose(g.ID, "Celeste Classic"))
	report, err = m.Find(ctx, g)
	require.NoError(t, err)
	assert.Equal(t, "Celeste Classic", report.Entry)

	_, err = m.Find(ctx, library.Game{ID: "l", Launcher: "lutris:1"})
	assert.ErrorIs(t, err, ErrNotSupported)

	waiting := g
	waiting.ID, waiting.Prefix = "w", filepath.Join(t.TempDir(), "unmade")
	report, err = m.Find(ctx, waiting)
	require.NoError(t, err)
	assert.True(t, report.Waiting)
}

func TestCoveredOnlyByPathsForThisKindOfGame(t *testing.T) {
	linux, windows := Game{}, Game{Windows: true}
	classic, err := Named(strings.NewReader(sample), "Celeste Classic")
	require.NoError(t, err)
	assert.False(t, linux.Covered(classic), "a Linux game has no AppData")
	assert.True(t, windows.Covered(classic))
	celeste, err := Named(strings.NewReader(sample), "Celeste")
	require.NoError(t, err)
	assert.True(t, linux.Covered(celeste))
	assert.False(t, linux.Covered(Entry{Files: map[string]Rule{"<home>/Library/Balatro": {Tags: []string{"save"}, When: []When{{OS: "mac"}}}}}))
}

func TestLogicalTakesTheClosestPlace(t *testing.T) {
	places := map[string]string{"<home>": "/home/me", "<xdgData>": "/home/me/.local/share", "<base>": "/games/Balatro", "<root>": "/games"}
	for folder, want := range map[string]string{
		"/home/me/.local/share/love/Balatro": "<xdgData>/love/Balatro",
		"/home/me/.balatro/":                 "<home>/.balatro",
		"/games/Balatro/saves":               "<base>/saves",
		"/home/me/.local/share":              "<xdgData>",
	} {
		got, err := Logical(folder, places)
		require.NoError(t, err, folder)
		assert.Equal(t, want, got, folder)
	}
	_, err := Logical("/etc/balatro", places)
	assert.ErrorIs(t, err, ErrOutside)
	_, err = Logical("/home/me", places)
	assert.ErrorIs(t, err, ErrWholeHome)
}

func TestFoldersAddedByHand(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(sample))
	}))
	defer server.Close()
	data := t.TempDir()
	t.Setenv("XDG_DATA_HOME", data)
	m := New(t.TempDir(), t.TempDir())
	m.URL, m.Client = server.URL, server.Client()
	ctx := context.Background()
	exe := filepath.Join(t.TempDir(), "Celeste Classic", "start")
	put(t, exe, "#!/bin/sh\n")
	g := library.Game{ID: "cc", Name: "Celeste Classic", Exec: exe}

	report, err := m.Find(ctx, g)
	require.NoError(t, err)
	assert.Equal(t, "Celeste Classic", report.Entry)
	assert.False(t, report.Covered)
	assert.Equal(t, data, report.Start)

	saves := filepath.Join(data, "love", "Classic [1]")
	put(t, filepath.Join(saves, "1", "save.jkr"), "ante 8")
	require.NoError(t, m.AddFolder(g, saves))
	require.NoError(t, m.AddFolder(g, saves+"/"), "the same folder is added once")
	report, err = m.Find(ctx, g)
	require.NoError(t, err)
	assert.Equal(t, []Folder{{Logical: "<xdgData>/love/Classic [1]", Path: saves}}, report.Folders)
	require.Len(t, report.Files, 1)
	assert.Equal(t, "<xdgData>/love/Classic [1]/1/save.jkr", report.Files[0].Logical)

	made, err := m.BackUp(ctx, g, KindYou, 5)
	require.NoError(t, err)
	assert.True(t, made)
	backups, err := m.List(g.ID)
	require.NoError(t, err)
	put(t, filepath.Join(saves, "1", "save.jkr"), "ante 1")
	_, err = m.Restore(ctx, g, backups[0].File, 5)
	require.NoError(t, err)
	content, err := os.ReadFile(filepath.Join(saves, "1", "save.jkr"))
	require.NoError(t, err)
	assert.Equal(t, "ante 8", string(content))

	assert.ErrorIs(t, m.AddFolder(g, "/etc"), ErrOutside)
	require.NoError(t, m.RemoveFolder(g.ID, "<xdgData>/love/Classic [1]"))
	report, err = m.Find(ctx, g)
	require.NoError(t, err)
	assert.Empty(t, report.Folders)
	assert.Empty(t, report.Files)
}

func TestFolderInAPrefix(t *testing.T) {
	g, low := windowsGame(t)
	logical, err := Logical(filepath.Join(low, "deep"), GameOf(g).Places("/home/me", "me"))
	require.NoError(t, err)
	assert.Equal(t, "<winLocalAppDataLow>/Team Cherry/Hollow Knight/deep", logical)
}

func TestOneDownloadAndNoWaitingForANewerOne(t *testing.T) {
	var sent atomic.Int32
	release := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Header.Get("If-None-Match") == `"v1"`:
			<-release
			w.WriteHeader(http.StatusNotModified)
		default:
			sent.Add(1)
			time.Sleep(50 * time.Millisecond)
			w.Header().Set("ETag", `"v1"`)
			_, _ = w.Write([]byte(sample))
		}
	}))
	defer server.Close()
	m := New(t.TempDir(), t.TempDir())
	m.URL, m.Client = server.URL, server.Client()
	ctx := context.Background()
	g, _ := windowsGame(t)

	assert.False(t, m.Ready())
	errs := make(chan error, 2)
	for range 2 {
		go func() {
			_, err := m.Find(ctx, g)
			errs <- err
		}()
	}
	require.NoError(t, <-errs)
	require.NoError(t, <-errs)
	assert.Equal(t, int32(1), sent.Load(), "both waited for the same download")
	assert.True(t, m.Ready())
	idx := m.readIndex()
	require.Contains(t, idx.Games, g.ID)

	old := time.Now().Add(-2 * manifestAge)
	require.NoError(t, os.Chtimes(m.manifest, old, old))
	start := time.Now()
	report, err := m.Find(ctx, g)
	require.NoError(t, err)
	assert.Equal(t, "Hollow Knight", report.Entry)
	assert.Less(t, time.Since(start), time.Second, "the copy here is used while a newer one is asked for")

	close(release)
	require.Eventually(t, func() bool { return Fresh(m.manifest) }, 5*time.Second, 10*time.Millisecond)
	m.downloading.Lock()
	defer m.downloading.Unlock()
	assert.Equal(t, idx, m.readIndex(), "an unchanged manifest keeps what was found")
}

func TestWhereListsEachFolderOnce(t *testing.T) {
	g, low := windowsGame(t)
	game := GameOf(g)
	entry, err := Named(strings.NewReader(sample), "Hollow Knight")
	require.NoError(t, err)
	places := game.Places("/home/me", "me")
	files := game.Files(entry, places)

	where := game.Where(entry, places, files)
	require.Len(t, where, 1, "the saves and the settings are in one folder")
	assert.Equal(t, Place{Path: low, Files: 2, Bytes: int64(len("slot one") + len("{}")), Exists: true}, where[0])

	empty := game.Where(Entry{Files: map[string]Rule{"<winAppData>/Gone/save.dat": {Tags: []string{"save"}}}}, places, nil)
	assert.Equal(t, []Place{{Path: filepath.Join(places["<winAppData>"], "Gone")}}, empty)
}

func TestBackUpAllAndDelete(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(sample))
	}))
	defer server.Close()
	data := t.TempDir()
	t.Setenv("XDG_DATA_HOME", data)
	m := New(t.TempDir(), t.TempDir())
	m.URL, m.Client = server.URL, server.Client()
	ctx := context.Background()
	hollow, _ := windowsGame(t)
	put(t, filepath.Join(data, "Celeste", "Saves", "0.celeste"), "zero")
	celesteExe := filepath.Join(t.TempDir(), "Celeste", "Celeste")
	put(t, celesteExe, "")
	celeste := library.Game{ID: "ce", Name: "Celeste", Exec: celesteExe}
	nothing := library.Game{ID: "no", Name: "Unknown", Exec: celesteExe + "2"}
	steam := library.Game{ID: "st", Name: "Celeste", Launcher: "steam:504230"}
	require.NoError(t, m.Choose(nothing.ID, "Gone From The Manifest"))

	var steps [][2]int
	made, failed, err := m.BackUpAll(ctx, []library.Game{hollow, celeste, nothing, steam}, KindYou, 5, func(done, total int) { steps = append(steps, [2]int{done, total}) })
	require.NoError(t, err)
	assert.Equal(t, 2, made)
	assert.Empty(t, failed)
	assert.Equal(t, [][2]int{{0, 3}, {1, 3}, {2, 3}}, steps, "the Steam game is not one of them")
	made, _, err = m.BackUpAll(ctx, []library.Game{hollow, celeste}, KindYou, 5, nil)
	require.NoError(t, err)
	assert.Zero(t, made, "nothing changed")

	put(t, filepath.Join(data, "Celeste", "Saves", "huge.celeste"), "")
	require.NoError(t, os.Truncate(filepath.Join(data, "Celeste", "Saves", "huge.celeste"), largest+1))
	made, failed, err = m.BackUpAll(ctx, []library.Game{hollow, celeste}, KindYou, 5, nil)
	require.NoError(t, err)
	assert.Zero(t, made)
	assert.Equal(t, []Failure{{Game: "Celeste", Error: ErrTooLarge.Error()}}, failed)
	require.NoError(t, os.Remove(filepath.Join(data, "Celeste", "Saves", "huge.celeste")))

	backups, err := m.List(celeste.ID)
	require.NoError(t, err)
	require.Len(t, backups, 1)
	require.NoError(t, m.Delete(celeste.ID, backups[0].File))
	backups, err = m.List(celeste.ID)
	require.NoError(t, err)
	assert.Empty(t, backups)
	assert.ErrorIs(t, m.Delete(celeste.ID, "../../library.json"), ErrNoBackup)
}

func TestRestoringTheOldestBackupKeepsIt(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(sample))
	}))
	defer server.Close()
	data := t.TempDir()
	t.Setenv("XDG_DATA_HOME", data)
	m := New(t.TempDir(), t.TempDir())
	m.URL, m.Client = server.URL, server.Client()
	ctx := context.Background()
	save := filepath.Join(data, "Celeste", "Saves", "0.celeste")
	exe := filepath.Join(t.TempDir(), "Celeste", "Celeste")
	put(t, exe, "")
	celeste := library.Game{ID: "ce", Name: "Celeste", Exec: exe}

	at := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	for i, content := range []string{"first", "second", "third"} {
		put(t, save, content)
		report, err := m.Find(ctx, celeste)
		require.NoError(t, err)
		_, made, err := m.Save(celeste.ID, celeste.Name, report.Entry, KindPlay, report.Files, 5, at.Add(time.Duration(i)*time.Hour))
		require.NoError(t, err)
		require.True(t, made)
	}
	backups, err := m.List(celeste.ID)
	require.NoError(t, err)
	require.Len(t, backups, 3)

	put(t, save, "now")
	_, err = m.Restore(ctx, celeste, backups[2].File, 2)
	require.NoError(t, err, "the picked backup is not pruned away first")
	got, err := os.ReadFile(save)
	require.NoError(t, err)
	assert.Equal(t, "first", string(got))
}

func TestTheStoreStaysInItsFolder(t *testing.T) {
	root := t.TempDir()
	outside := filepath.Join(root, "x.zip")
	put(t, outside, "not a backup of saves")
	s := Store{Dir: filepath.Join(root, "store", "saves")}
	for _, id := range []string{"..", "../..", "a/../..", `..\..`, ""} {
		assert.ErrorIs(t, s.Delete(id, "x.zip"), ErrNoBackup, id)
		_, err := s.List(id)
		assert.ErrorIs(t, err, ErrNoBackup, id)
		_, err = s.Restore(id, "x.zip", nil)
		assert.ErrorIs(t, err, ErrNoBackup, id)
	}
	assert.FileExists(t, outside)
}
