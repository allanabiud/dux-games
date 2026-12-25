package backend

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/allanabiud/dux-games/core/internal/compat"
	"github.com/allanabiud/dux-games/core/internal/library"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func ownBuild(t *testing.T, name string) string {
	t.Helper()
	dir := filepath.Join(os.Getenv("XDG_DATA_HOME"), "dgames", "runners", name)
	require.NoError(t, os.MkdirAll(dir, 0o755))
	for _, file := range []string{"proton", "toolmanifest.vdf"} {
		require.NoError(t, os.WriteFile(filepath.Join(dir, file), nil, 0o755))
	}
	return dir
}

func TestLatestRetiresUnusedBuilds(t *testing.T) {
	b := startBackend(t)
	old, pinned := ownBuild(t, "GE-Proton9-0"), ownBuild(t, "GE-Proton8-5")
	ownBuild(t, "GE-Proton9-1")
	ownBuild(t, "proton-cachyos-11.0-20261204-slr-x86_64")
	exe := filepath.Join(t.TempDir(), "game.exe")
	require.NoError(t, os.WriteFile(exe, nil, 0o644))
	_, err := b.library.Add("", library.Game{Name: "Pinned", Platform: library.Windows, Exec: exe, Runner: pinned})
	require.NoError(t, err)
	_, err = b.library.Add("", library.Game{Name: "Follows", Platform: library.Windows, Exec: exe, Runner: compat.Latest("GE-Proton")})
	require.NoError(t, err)
	_, err = b.library.Add("", library.Game{Name: "Lutris", Platform: library.Windows, Launcher: "lutris:1", Runner: compat.Latest("Proton-CachyOS")})
	require.NoError(t, err)

	assert.Equal(t, []string{"GE-Proton"}, b.latestInUse(), "a launcher's own game does not count")
	require.NoError(t, b.compat.SetDefault(compat.Latest("Proton-CachyOS")))
	assert.ElementsMatch(t, []string{"GE-Proton", "Proton-CachyOS"}, b.latestInUse())
	require.NoError(t, b.compat.SetDefault(""))

	b.retire(pinned)
	assert.DirExists(t, pinned, "a game was set to it")
	b.retire(old)
	assert.NoDirExists(t, old)
}
