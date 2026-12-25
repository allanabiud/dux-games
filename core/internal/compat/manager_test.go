package compat

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"math/rand/v2"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/allanabiud/dux-games/core/internal/library"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type entry struct {
	name, content, link string
	kind                byte
}

func pack(t *testing.T, compressed bool, entries ...entry) []byte {
	t.Helper()
	var plain bytes.Buffer
	w := tar.NewWriter(&plain)
	for _, e := range entries {
		kind := e.kind
		if kind == 0 {
			kind = tar.TypeReg
		}
		require.NoError(t, w.WriteHeader(&tar.Header{Name: e.name, Typeflag: kind, Linkname: e.link, Size: int64(len(e.content)), Mode: 0o755, ModTime: time.Unix(1000, 0)}))
		_, err := w.Write([]byte(e.content))
		require.NoError(t, err)
	}
	require.NoError(t, w.Close())
	if !compressed {
		return plain.Bytes()
	}
	var out bytes.Buffer
	z := gzip.NewWriter(&out)
	_, err := z.Write(plain.Bytes())
	require.NoError(t, err)
	require.NoError(t, z.Close())
	return out.Bytes()
}

func protonEntries(noise string) []entry {
	return []entry{
		{name: "GE-Proton9-1/", kind: tar.TypeDir},
		{name: "GE-Proton9-1/proton", content: "#!/bin/sh\n"},
		{name: "GE-Proton9-1/toolmanifest.vdf", content: "x"},
		{name: "GE-Proton9-1/files/lib/a.so", content: noise},
		{name: "GE-Proton9-1/files/lib/b.so", kind: tar.TypeSymlink, link: "a.so"},
		{name: "GE-Proton9-1/files/lib/c.so", kind: tar.TypeLink, link: "GE-Proton9-1/files/lib/a.so"},
	}
}

func noise(size int) string {
	raw := make([]byte, size)
	for i := range raw {
		raw[i] = byte(rand.IntN(256))
	}
	return string(raw)
}

func sum(data []byte) string {
	hash := sha256.Sum256(data)
	return hex.EncodeToString(hash[:])
}

type fakeGitHub struct {
	proton   []byte
	cachyos  []byte
	sum      string
	requests atomic.Int32
	serve    http.HandlerFunc
}

func (f *fakeGitHub) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	switch {
	case strings.HasPrefix(r.URL.Path, "/cachyos/"):
		http.ServeContent(w, r, "", time.Time{}, bytes.NewReader(f.cachyos))
	case strings.Contains(r.URL.Path, "proton-ge-custom"):
		file := asset{Name: "GE-Proton9-1.tar.gz", Size: int64(len(f.proton)), URL: "http://" + r.Host + "/file", Digest: "sha256:" + f.sum}
		if runtime.GOARCH == "arm64" {
			file.Name = "GE-Proton9-1-aarch64.tar.gz"
		}
		_ = json.NewEncoder(w).Encode([]release{
			{Tag: "GE-Proton9-2", Assets: []asset{{Name: "GE-Proton9-2.tar.gz", URL: "no checksum"}}},
			{Tag: "../evil", Assets: []asset{file}},
			{Tag: "GE-Proton9-1", Assets: []asset{file}},
			{Tag: "GE-Proton9-0", Assets: []asset{file}},
		})
	case strings.Contains(r.URL.Path, "proton-cachyos"):
		if f.cachyos == nil {
			_, _ = w.Write([]byte("[]"))
			return
		}
		file := func(name string, data []byte) asset {
			return asset{Name: name, Size: int64(len(data)), URL: "http://" + r.Host + "/cachyos/" + name, Digest: "sha256:" + sum(data)}
		}
		base := "proton-cachyos-11.0-20261204-slr-"
		_ = json.NewEncoder(w).Encode([]release{
			{Tag: "cachyos-11.0-20261205-nightly", Prerelease: true, Assets: []asset{file(base+"x86_64.tar.xz", f.cachyos)}},
			{Tag: "cachyos-11.0-20261204-slr", Assets: []asset{
				file(base+"x86_64_v3.tar.xz", []byte("v3")), file(base+"x86_64-llvm.tar.xz", []byte("llvm")),
				file(base+"x86_64.sha512sum", []byte("sum")), file(base+"arm64.tar.xz", f.cachyos), file(base+"x86_64.tar.xz", f.cachyos),
			}},
		})

	case r.URL.Path == "/file":
		f.requests.Add(1)
		if f.serve != nil {
			f.serve(w, r)
			return
		}
		http.ServeContent(w, r, "", time.Time{}, bytes.NewReader(f.proton))
	}
}

func setupManager(t *testing.T, proton []byte) (*Manager, *fakeGitHub) {
	t.Helper()
	github := &fakeGitHub{proton: proton, sum: sum(proton)}
	server := httptest.NewServer(github)
	t.Cleanup(server.Close)
	bin, dir := t.TempDir(), t.TempDir()
	t.Setenv("PATH", bin)
	t.Setenv("HOME", dir)
	t.Setenv("XDG_DATA_HOME", dir)
	for _, name := range []string{"python3", "wine", "umu-run"} {
		require.NoError(t, os.WriteFile(filepath.Join(bin, name), []byte("#!/bin/sh\n"), 0o755))
	}
	old := retryPause
	retryPause = time.Millisecond
	t.Cleanup(func() { retryPause = old })
	m := NewManager(filepath.Join(dir, "data"), filepath.Join(dir, "cache"), filepath.Join(dir, "config"), func() {}, func(string) {})
	m.api = server.URL
	// Nothing goes to the real GitHub.
	m.dxvkSource.url = server.URL + "/file?dxvk"
	m.hasVulkan = func() bool { return true }
	m.setup = func(context.Context, string, string) error { return nil }
	return m, github
}

// waitDone returns what is left of the download, which is nothing when it worked.
func waitDone(t *testing.T, m *Manager) Download {
	t.Helper()
	require.Eventually(t, func() bool { return m.Installing() == "" }, 10*time.Second, 5*time.Millisecond)
	if left := m.Downloads(); len(left) > 0 {
		return left[0]
	}
	return Download{}
}

// slowly serves the first half of what was asked for and then keeps the connection open.
func slowly(github *fakeGitHub) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Length", strconv.Itoa(len(github.proton)))
		_, _ = w.Write(github.proton[:len(github.proton)/2])
		w.(http.Flusher).Flush()
		<-r.Context().Done()
	}
}

func waitHalf(t *testing.T, m *Manager, github *fakeGitHub) {
	t.Helper()
	require.Eventually(t, func() bool {
		info, err := os.Stat(m.partFile("GE-Proton9-1"))
		return err == nil && info.Size() == int64(len(github.proton)/2)
	}, 5*time.Second, 5*time.Millisecond)
}

func TestInstallUseAndRemove(t *testing.T) {
	m, _ := setupManager(t, pack(t, true, protonEntries(noise(4096))...))
	builds, err := m.Available(t.Context())
	require.NoError(t, err)
	require.Len(t, builds, 2)
	assert.Equal(t, "GE-Proton9-1", builds[0].Name)
	assert.True(t, builds[0].Newest)
	assert.False(t, builds[1].Newest)

	require.NoError(t, m.Install(t.Context(), "GE-Proton9-1", ""))
	assert.Empty(t, waitDone(t, m).Error)
	home := filepath.Join(m.runnersDir, "GE-Proton9-1")
	linked, err := os.ReadFile(filepath.Join(home, "files/lib/b.so"))
	require.NoError(t, err)
	assert.Len(t, linked, 4096)
	assert.Len(t, m.List(), 2)
	assert.Equal(t, home, m.Default(m.List()))
	assert.ErrorContains(t, m.Install(t.Context(), "GE-Proton9-1", ""), "already installed")
	assert.NoFileExists(t, m.partFile("GE-Proton9-1"))

	require.NoError(t, m.SetDefault(Wine))
	again := NewManager(filepath.Dir(m.runnersDir), t.TempDir(), filepath.Dir(m.defaultFile), func() {}, func(string) {})
	assert.Equal(t, Wine, again.Default(again.List()))
	assert.Error(t, m.SetDefault("/nope"))

	assert.Error(t, m.Remove(Wine))
	assert.Error(t, m.Remove(filepath.Join(home, "files")))
	assert.Error(t, m.Remove(m.runnersDir+"/../runners"))
	require.NoError(t, m.Remove(home))
	assert.Len(t, m.List(), 1)
	left, _ := os.ReadDir(m.runnersDir)
	assert.Empty(t, left)
}

func TestInterruptedDownloadGoesOn(t *testing.T) {
	m, github := setupManager(t, pack(t, true, protonEntries(noise(900<<10))...))
	github.serve = func(w http.ResponseWriter, r *http.Request) {
		if github.requests.Load() < 3 {
			start := 0
			if from, ok := strings.CutPrefix(r.Header.Get("Range"), "bytes="); ok {
				start, _ = strconv.Atoi(strings.TrimSuffix(from, "-"))
				w.Header().Set("Content-Length", strconv.Itoa(len(github.proton)-start))
				w.WriteHeader(http.StatusPartialContent)
			} else {
				w.Header().Set("Content-Length", strconv.Itoa(len(github.proton)))
			}
			_, _ = w.Write(github.proton[start : start+300<<10])
			return
		}
		assert.Equal(t, "bytes="+strconv.Itoa(600<<10)+"-", r.Header.Get("Range"))
		http.ServeContent(w, r, "", time.Time{}, bytes.NewReader(github.proton))
	}
	require.NoError(t, m.Install(t.Context(), "GE-Proton9-1", ""))
	assert.Empty(t, waitDone(t, m).Error)
	assert.EqualValues(t, 3, github.requests.Load())
	assert.Len(t, m.List(), 2)
}

func TestDamagedDownloadIsNotUnpacked(t *testing.T) {
	m, github := setupManager(t, pack(t, true, protonEntries("x")...))
	github.sum = sum([]byte("something else"))
	require.NoError(t, m.Install(t.Context(), "GE-Proton9-1", ""))
	assert.Contains(t, waitDone(t, m).Error, "damaged")
	assert.Len(t, m.List(), 1)
	assert.NoFileExists(t, m.partFile("GE-Proton9-1"))
	assert.Equal(t, StageFailed, m.Downloads()[0].Stage)

	m.find("GE-Proton9-1").build.sha256 = sum(github.proton)
	require.NoError(t, m.Install(t.Context(), "GE-Proton9-1", ""))
	assert.Equal(t, Download{}, waitDone(t, m))
	assert.Len(t, m.List(), 2)
}

func TestCancelStopsAndCleansUp(t *testing.T) {
	m, github := setupManager(t, pack(t, true, protonEntries(noise(600<<10))...))
	github.serve = slowly(github)
	require.NoError(t, m.Install(t.Context(), "GE-Proton9-1", ""))
	waitHalf(t, m, github)
	m.Cancel("GE-Proton9-1")
	assert.Empty(t, m.Downloads())
	assert.NoFileExists(t, m.partFile("GE-Proton9-1"))
	assert.Len(t, m.List(), 1)
}

func TestPausedDownloadGoesOnAfterARestart(t *testing.T) {
	m, github := setupManager(t, pack(t, true, protonEntries(noise(600<<10))...))
	github.serve = slowly(github)
	require.NoError(t, m.Install(t.Context(), "GE-Proton9-1", ""))
	waitHalf(t, m, github)
	require.NoError(t, m.Pause("GE-Proton9-1"))
	assert.Error(t, m.Pause("GE-Proton9-1"))
	assert.Empty(t, m.Installing())
	assert.Equal(t, StagePaused, m.Downloads()[0].Stage)

	data := filepath.Dir(m.runnersDir)
	again := NewManager(data, filepath.Dir(m.cacheDir), filepath.Dir(m.defaultFile), func() {}, func(string) {})
	again.setup = m.setup
	left := again.Downloads()
	require.Len(t, left, 1)
	assert.Equal(t, StagePaused, left[0].Stage)
	assert.EqualValues(t, len(github.proton)/2, left[0].Done)

	github.serve = func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "bytes="+strconv.Itoa(len(github.proton)/2)+"-", r.Header.Get("Range"))
		http.ServeContent(w, r, "", time.Time{}, bytes.NewReader(github.proton))
	}
	require.NoError(t, again.Install(t.Context(), "GE-Proton9-1", ""))
	assert.Equal(t, Download{}, waitDone(t, again))
	assert.Len(t, again.List(), 2)
}

func TestTwoDownloadsAtOnce(t *testing.T) {
	m, github := setupManager(t, pack(t, true, protonEntries(noise(600<<10))...))
	hold := make(chan struct{})
	github.serve = func(w http.ResponseWriter, r *http.Request) {
		<-hold
		http.ServeContent(w, r, "", time.Time{}, bytes.NewReader(github.proton))
	}
	require.NoError(t, m.Install(t.Context(), "GE-Proton9-1", ""))
	require.NoError(t, m.Install(t.Context(), "GE-Proton9-0", ""))
	require.NoError(t, m.Install(t.Context(), "GE-Proton9-0", ""))
	assert.Len(t, m.Downloads(), 2)
	close(hold)
	assert.Equal(t, Download{}, waitDone(t, m))
	assert.Equal(t, []string{"GE-Proton9-1", "GE-Proton9-0", "Wine"}, names(m.List()))
}

func TestPauseAndResumeQuickly(t *testing.T) {
	m, github := setupManager(t, pack(t, true, protonEntries(noise(600<<10))...))
	github.serve = slowly(github)
	for range 20 {
		require.NoError(t, m.Install(t.Context(), "GE-Proton9-1", ""))
		require.NoError(t, m.Pause("GE-Proton9-1"))
	}
	github.serve = nil
	require.NoError(t, m.Install(t.Context(), "GE-Proton9-1", ""))
	assert.Equal(t, Download{}, waitDone(t, m))
	assert.Len(t, m.List(), 2)
	assert.NotZero(t, github.requests.Load())
}

func TestBuildStaysWhenSetupFails(t *testing.T) {
	m, _ := setupManager(t, pack(t, true, protonEntries("x")...))
	m.setup = func(context.Context, string, string) error { return errors.New("offline") }
	require.NoError(t, m.Install(t.Context(), "GE-Proton9-1", ""))
	assert.Equal(t, Download{}, waitDone(t, m))
	assert.Len(t, m.List(), 2)
}

func TestGetsUmuWhenThereIsNone(t *testing.T) {
	m, github := setupManager(t, pack(t, true, protonEntries("x")...))
	require.NoError(t, os.Remove(filepath.Join(os.Getenv("PATH"), "umu-run")))
	umu := pack(t, false, entry{name: "umu/umu-run", content: "#!/bin/sh\n"}, entry{name: "umu/umu_run.py", kind: tar.TypeSymlink, link: "umu-run"})
	github.serve = func(w http.ResponseWriter, r *http.Request) {
		data := github.proton
		if r.URL.Query().Has("umu") {
			data = umu
		}
		http.ServeContent(w, r, "", time.Time{}, bytes.NewReader(data))
	}
	m.umuSource = Build{Name: "umu", Size: int64(len(umu)), url: m.api + "/file?umu", sha256: sum(umu)}
	var used string
	m.setup = func(_ context.Context, umu, _ string) error { used = umu; return nil }
	require.NoError(t, m.Install(t.Context(), "GE-Proton9-1", ""))
	assert.Empty(t, waitDone(t, m).Error)
	assert.Equal(t, m.ownUmu, used)
	path, err := m.umu()
	require.NoError(t, err)
	assert.Equal(t, m.ownUmu, path)

	// A build from elsewhere is there without it.
	require.NoError(t, os.RemoveAll(m.umuDir))
	launch, err := m.Prepare(t.Context(), library.Game{Platform: library.Windows, Runner: filepath.Join(m.runnersDir, "GE-Proton9-1"), Prefix: t.TempDir()})
	require.NoError(t, err)
	assert.Equal(t, []string{path}, launch.Command)
	require.NoError(t, os.RemoveAll(m.umuDir))
	github.serve = func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNotFound) }
	_, err = m.Prepare(t.Context(), library.Game{Platform: library.Windows, Runner: filepath.Join(m.runnersDir, "GE-Proton9-1"), Prefix: t.TempDir()})
	assert.ErrorContains(t, err, "cannot get umu")
}

func TestExtractStaysInItsFolder(t *testing.T) {
	for name, entries := range map[string][]entry{
		"parent path":       {{name: "../evil", content: "x"}},
		"absolute path":     {{name: "/tmp/../evil", content: "x"}},
		"through a link":    {{name: "out", kind: tar.TypeSymlink, link: ".."}, {name: "out/evil", content: "x"}},
		"hard link outside": {{name: "a", kind: tar.TypeLink, link: "../secret"}},
		"overwrites a file": {{name: "a", content: "x"}, {name: "a", content: "y"}},
	} {
		t.Run(name, func(t *testing.T) {
			parent := t.TempDir()
			require.NoError(t, os.WriteFile(filepath.Join(parent, "secret"), []byte("s"), 0o600))
			err := extract(t.Context(), bytes.NewReader(pack(t, true, entries...)), gzipTar, filepath.Join(parent, "in"))
			assert.Error(t, err)
			assert.NoFileExists(t, filepath.Join(parent, "evil"))
		})
	}
}

func TestCleanDropsHalfUnpackedBuilds(t *testing.T) {
	m, _ := setupManager(t, nil)
	half := filepath.Join(m.runnersDir, temporaryMark+"GE-Proton9-1.new", "GE-Proton9-1")
	require.NoError(t, os.MkdirAll(half, 0o755))
	elsewhere := t.TempDir()
	m.Folder = func() string { return elsewhere }
	kept := []string{filepath.Join(m.runnersDir, "Custom"), filepath.Join(elsewhere, ".config")}
	for _, dir := range kept {
		require.NoError(t, os.MkdirAll(dir, 0o755))
	}
	m.Clean()
	assert.NoDirExists(t, half)
	for _, dir := range kept {
		assert.DirExists(t, dir)
	}
}

func TestBuildsStayListedWhenTheFolderChanges(t *testing.T) {
	m, _ := setupManager(t, pack(t, true, protonEntries(noise(4096))...))
	elsewhere := t.TempDir()
	m.Folder = func() string { return elsewhere }
	require.NoError(t, m.Install(t.Context(), "GE-Proton9-1", ""))
	assert.Empty(t, waitDone(t, m).Error)
	home := filepath.Join(elsewhere, "GE-Proton9-1")
	assert.DirExists(t, home)

	again := NewManager(filepath.Dir(m.runnersDir), t.TempDir(), filepath.Dir(m.defaultFile), func() {}, func(string) {})
	assert.Contains(t, names(again.List()), "GE-Proton9-1")
	require.NoError(t, again.Remove(home))
	assert.NoDirExists(t, home)
	assert.DirExists(t, elsewhere)
}

func TestProtonCachyOS(t *testing.T) {
	xz, err := exec.LookPath("xz")
	if err != nil {
		t.Skip("xz is not installed")
	}
	if runtime.GOARCH != "amd64" {
		t.Skip("the fake release only has an x86_64 build that fits")
	}
	name := "proton-cachyos-11.0-20261204-slr"
	var entries []entry
	for _, e := range protonEntries(noise(4096)) {
		e.name = strings.Replace(e.name, "GE-Proton9-1", name+"-x86_64", 1)
		e.link = strings.Replace(e.link, "GE-Proton9-1", name+"-x86_64", 1)
		entries = append(entries, e)
	}
	compress := exec.Command(xz, "--compress", "--stdout")
	compress.Stdin = bytes.NewReader(pack(t, false, entries...))
	archive, err := compress.Output()
	require.NoError(t, err)

	m, github := setupManager(t, pack(t, true, protonEntries(noise(16))...))
	github.cachyos = archive
	require.NoError(t, os.Symlink(xz, filepath.Join(filepath.SplitList(os.Getenv("PATH"))[0], "xz")))
	builds, err := m.Available(t.Context())
	require.NoError(t, err)
	assert.Equal(t, Build{Name: name, Project: "Proton-CachyOS", Size: int64(len(archive)), Newest: true}, Build{Name: builds[2].Name, Project: builds[2].Project, Size: builds[2].Size, Newest: builds[2].Newest})
	assert.Equal(t, "Proton-CachyOS", ProjectOf(name))

	require.NoError(t, m.Install(t.Context(), name, ""))
	assert.Empty(t, waitDone(t, m).Error)
	linked, err := os.ReadFile(filepath.Join(m.runnersDir, name, "files/lib/b.so"))
	require.NoError(t, err)
	assert.Len(t, linked, 4096)
}

func TestUpdateReplacesTheOldBuild(t *testing.T) {
	m, _ := setupManager(t, pack(t, true, protonEntries(noise(16))...))
	old := filepath.Join(m.runnersDir, "GE-Proton9-0")
	require.NoError(t, os.MkdirAll(filepath.Join(old, "files"), 0o755))
	for _, file := range []string{"proton", "toolmanifest.vdf"} {
		require.NoError(t, os.WriteFile(filepath.Join(old, file), nil, 0o755))
	}
	require.NoError(t, m.remember(m.runnersDir))
	require.NoError(t, m.SetDefault(old))
	replaced := make(chan []string, 1)
	m.Replaced = func(before, after string) { replaced <- []string{before, after} }

	newest, err := m.Newest(t.Context(), old)
	require.NoError(t, err)
	assert.Equal(t, "GE-Proton9-1", newest.Name)
	_, err = m.Newest(t.Context(), Wine)
	assert.Error(t, err)

	require.NoError(t, m.Install(t.Context(), newest.Name, old))
	assert.Empty(t, waitDone(t, m).Error)
	updated := filepath.Join(m.runnersDir, "GE-Proton9-1")
	select {
	case got := <-replaced:
		assert.Equal(t, []string{old, updated}, got)
	case <-time.After(5 * time.Second):
		t.Fatal("the old build was not replaced")
	}
	_, err = m.Newest(t.Context(), updated)
	assert.ErrorContains(t, err, "is the newest")

	require.NoError(t, m.TakeOver(old, updated))
	assert.Equal(t, updated, m.chosenRunner())
}

func TestUpdateLatestGetsTheNewestAndNamesWhatItReplaces(t *testing.T) {
	m, _ := setupManager(t, pack(t, true, protonEntries(noise(64))...))
	name, previous, err := m.UpdateLatest(t.Context(), "GE-Proton")
	require.NoError(t, err)
	assert.Equal(t, "GE-Proton9-1", name)
	assert.Empty(t, previous, "nothing was installed")
	assert.Empty(t, waitDone(t, m).Error)

	name, _, err = m.UpdateLatest(t.Context(), "GE-Proton")
	require.NoError(t, err)
	assert.Empty(t, name, "the newest is there")

	require.NoError(t, m.Remove(filepath.Join(m.runnersDir, "GE-Proton9-1")))
	require.NoError(t, m.Install(t.Context(), "GE-Proton9-0", ""))
	assert.Empty(t, waitDone(t, m).Error)
	name, previous, err = m.UpdateLatest(t.Context(), "GE-Proton")
	require.NoError(t, err)
	assert.Equal(t, "GE-Proton9-1", name)
	assert.Equal(t, filepath.Join(m.runnersDir, "GE-Proton9-0"), previous)
	assert.Empty(t, waitDone(t, m).Error)
	assert.Equal(t, filepath.Join(m.runnersDir, "GE-Proton9-1"), Resolve(Latest("GE-Proton"), m.List()))

	_, _, err = m.UpdateLatest(t.Context(), "Nothing")
	assert.Error(t, err)
}
