package compat

import (
	"archive/tar"
	"bytes"
	"net/http"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/allanabiud/dux-games/core/internal/library"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func dxvkRelease(t *testing.T) []byte {
	t.Helper()
	entries := []entry{{name: "dxvk-" + dxvkVersion + "/", kind: tar.TypeDir}}
	for _, bits := range []string{"x32", "x64"} {
		for _, name := range dxvkDlls {
			entries = append(entries, entry{name: "dxvk-" + dxvkVersion + "/" + bits + "/" + name + ".dll", content: bits + " " + name})
		}
	}
	return pack(t, true, entries...)
}

func TestDXVKForWineGames(t *testing.T) {
	m, github := setupManager(t, nil)
	release := dxvkRelease(t)
	github.serve = func(w http.ResponseWriter, r *http.Request) {
		http.ServeContent(w, r, "", time.Time{}, bytes.NewReader(release))
	}
	m.dxvkSource = Build{Name: "dxvk", Size: int64(len(release)), url: m.api + "/file", sha256: sum(release)}
	prefix := filepath.Join(t.TempDir(), "game")
	game := library.Game{Platform: library.Windows, Runner: Wine, Prefix: prefix, Dlls: map[string]string{"dxgi": "b"}}

	launch, err := m.Prepare(t.Context(), game)
	require.NoError(t, err)
	assert.Equal(t, "d3d8,d3d9,d3d10core,d3d11,dxgi=n,b;dxgi=b;winemenubuilder.exe=d", launch.Env["WINEDLLOVERRIDES"])
	read := func(path string) string {
		data, err := os.ReadFile(filepath.Join(prefix, "drive_c/windows", path))
		require.NoError(t, err)
		return string(data)
	}
	assert.Equal(t, "x64 d3d11", read("system32/d3d11.dll"))
	assert.Equal(t, "x32 d3d9", read("syswow64/d3d9.dll"))

	// Started again, it needs no download.
	github.serve = func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNotFound) }
	_, err = m.Prepare(t.Context(), game)
	require.NoError(t, err)
	assert.Equal(t, int32(1), github.requests.Load())

	// A 32-bit prefix takes the 32-bit libraries in its only folder.
	old := filepath.Join(t.TempDir(), "old")
	require.NoError(t, os.MkdirAll(filepath.Join(old, "drive_c/windows/system32"), 0o755))
	_, err = m.Prepare(t.Context(), library.Game{Platform: library.Windows, Runner: Wine, Prefix: old})
	require.NoError(t, err)
	data, err := os.ReadFile(filepath.Join(old, "drive_c/windows/system32/d3d11.dll"))
	require.NoError(t, err)
	assert.Equal(t, "x32 d3d11", string(data))
	assert.NoDirExists(t, filepath.Join(old, "drive_c/windows/syswow64"))
}

func TestNoDXVK(t *testing.T) {
	m, github := setupManager(t, nil)
	github.serve = func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNotFound) }
	m.dxvkSource.url = m.api + "/file"
	prefix := filepath.Join(t.TempDir(), "game")

	off := library.Game{Platform: library.Windows, Runner: Wine, Prefix: prefix, NoDXVK: true}
	launch, err := m.Prepare(t.Context(), off)
	require.NoError(t, err)
	assert.Equal(t, "winemenubuilder.exe=d", launch.Env["WINEDLLOVERRIDES"])
	assert.False(t, m.UsesDXVK(off))

	off.NoDXVK = false
	m.hasVulkan = func() bool { return false }
	assert.False(t, m.UsesDXVK(off))
	_, err = m.Prepare(t.Context(), off)
	require.NoError(t, err)
	assert.NoDirExists(t, filepath.Join(prefix, "drive_c"))

	m.hasVulkan = func() bool { return true }
	_, err = m.Prepare(t.Context(), off)
	require.ErrorContains(t, err, "cannot get DXVK")
}

func TestDXVKFromTheSettings(t *testing.T) {
	m, github := setupManager(t, nil)
	release := dxvkRelease(t)
	github.serve = func(w http.ResponseWriter, r *http.Request) {
		http.ServeContent(w, r, "", time.Time{}, bytes.NewReader(release))
	}
	m.dxvkSource = Build{Name: "dxvk", Size: int64(len(release)), url: m.api + "/file", sha256: sum(release)}
	var seen []float64
	m.changed = func() { seen = append(seen, m.dxvkProgress()) }

	state := m.State()["dxvk"].(DXVKState)
	assert.Equal(t, DXVKState{Usable: true, Version: dxvkVersion, Progress: -1}, state)
	require.NoError(t, m.GetDXVK(t.Context()))
	assert.Equal(t, 0.0, seen[0])
	assert.Equal(t, -1.0, seen[len(seen)-1])
	state = m.State()["dxvk"].(DXVKState)
	assert.True(t, state.Downloaded)
	assert.Positive(t, state.Size)

	require.NoError(t, m.RemoveDXVK())
	assert.False(t, m.State()["dxvk"].(DXVKState).Downloaded)
	m.hasVulkan = func() bool { return false }
	assert.False(t, m.State()["dxvk"].(DXVKState).Usable)
}
