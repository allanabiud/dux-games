package install

import (
	"archive/zip"
	"bytes"
	"context"
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type packed struct {
	name, content string
	mode          fs.FileMode
}

// gogInstaller is a script with an archive behind it, like GOG's.
func gogInstaller(t *testing.T, extra ...packed) string {
	t.Helper()
	var archive bytes.Buffer
	w := zip.NewWriter(&archive)
	for _, file := range append([]packed{
		{"data/noarch/", "", fs.ModeDir | 0o755},
		{"data/noarch/gameinfo", "The Game: Prologue\n1.0\n", 0o644},
		{"data/noarch/start.sh", "#!/bin/sh\n", 0o777},
		{"data/noarch/docs/End User License Agreement.txt", "be nice", 0o644},
		{"data/options/menu_item/x", "", 0o644},
		{"scripts/config.lua", "", 0o644},
	}, extra...) {
		header := &zip.FileHeader{Name: file.name, Method: zip.Deflate}
		header.SetMode(file.mode)
		out, err := w.CreateHeader(header)
		require.NoError(t, err)
		_, err = out.Write([]byte(file.content))
		require.NoError(t, err)
	}
	require.NoError(t, w.Close())
	return put(t, filepath.Join(t.TempDir(), "the_game_1_0.sh"), append([]byte("#!/bin/sh\nlabel=\"x\"\n"), archive.Bytes()...))
}

func TestUnpackGOG(t *testing.T) {
	file := gogInstaller(t,
		packed{"data/noarch/game/big.split00", "one", 0o755},
		packed{"data/noarch/game/big.split01", "two", 0o755},
		packed{"data/noarch/support/split_files", "game/big\n", 0o644},
		packed{"data/noarch/game/link", "big", fs.ModeSymlink | 0o777},
	)
	info, err := Inspect(file)
	require.NoError(t, err)
	assert.Equal(t, Info{Name: "The Game: Prologue", Kind: GOG, License: true}, info)
	license, err := License(file)
	require.NoError(t, err)
	assert.Equal(t, "be nice", string(license))

	dir := filepath.Join(t.TempDir(), "The Game")
	var last float64
	require.NoError(t, Unpack(t.Context(), file, dir, func(done float64) { last = done }))
	assert.InDelta(t, 1, last, 0.001)
	joined, err := os.ReadFile(filepath.Join(dir, "game/link"))
	require.NoError(t, err)
	assert.Equal(t, "onetwo", string(joined))
	assert.NoFileExists(t, filepath.Join(dir, "game/big.split00"))
	assert.NoDirExists(t, dir+partMark)
	start, err := os.Stat(filepath.Join(dir, "start.sh"))
	require.NoError(t, err)
	assert.Equal(t, fs.FileMode(0o755), start.Mode().Perm())
	found := FindLinux(dir, nil)
	require.NotEmpty(t, found)
	assert.Equal(t, "start.sh", found[0].Name)

	assert.ErrorContains(t, Unpack(t.Context(), file, dir, func(float64) {}), "already has files")
}

func TestUnpackLeavesNothingBehind(t *testing.T) {
	parent := t.TempDir()
	dir := filepath.Join(parent, "game")
	ctx, cancel := context.WithCancel(t.Context())
	assert.ErrorIs(t, Unpack(ctx, gogInstaller(t), dir, func(float64) { cancel() }), context.Canceled)
	for _, evil := range []packed{
		{"data/noarch/../../escaped", "x", 0o644},
		{"data/noarch/support/split_files", "../../escaped\n", 0o644},
	} {
		assert.Error(t, Unpack(t.Context(), gogInstaller(t, evil), dir, func(float64) {}))
	}
	left, err := os.ReadDir(parent)
	require.NoError(t, err)
	assert.Empty(t, left)
}

func TestOtherLinuxInstallers(t *testing.T) {
	bin := t.TempDir()
	t.Setenv("PATH", bin)
	t.Setenv("TERMINAL", "")
	odd := gogInstaller(t, packed{"data/x86_64/game", "", 0o755})
	info, err := Inspect(odd)
	require.NoError(t, err)
	assert.Equal(t, Info{Name: "x", Kind: Script}, info)
	_, err = Command(odd, Script, "/games/x")
	assert.ErrorIs(t, err, errNoTerminal)

	require.NoError(t, os.WriteFile(filepath.Join(bin, "foot"), []byte("#!/bin/sh\n"), 0o755))
	command, err := Command(odd, Script, "/games/x")
	require.NoError(t, err)
	assert.Equal(t, []string{filepath.Join(bin, "foot"), "-e", "/bin/sh", odd}, command)

	program := put(t, filepath.Join(t.TempDir(), "game-1.0.run"), []byte("\x7fELF\x02\x01\x01\x00\x00\x00\x00\x00"))
	_, err = Command(program, Script, "/games/x")
	assert.ErrorIs(t, err, ErrNotExecutable)
	_, err = Inspect(put(t, filepath.Join(t.TempDir(), "a"), []byte("\x7fELF\x02\x01\x01\x00AI\x02\x00")))
	assert.ErrorContains(t, err, "AppImage")
	_, err = Inspect(put(t, filepath.Join(t.TempDir(), "a.sh"), []byte("hello")))
	assert.ErrorContains(t, err, "not an installer")
}

func TestFindLinuxFollowsNewMenuEntries(t *testing.T) {
	data, game := t.TempDir(), filepath.Join(t.TempDir(), "My Game")
	t.Setenv("XDG_DATA_HOME", data)
	start := put(t, filepath.Join(game, "start.sh"), []byte("#!/bin/sh\n"))
	entry := put(t, filepath.Join(data, "applications/game.desktop"), []byte("[Desktop Entry]\nExec=\""+start+"\" %u\n"))
	found := FindLinux(t.TempDir(), nil)
	require.Len(t, found, 1)
	assert.Equal(t, start, found[0].Exec)
	assert.Empty(t, FindLinux(t.TempDir(), []string{entry}))
}
