package compat

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/allanabiud/dux-games/core/internal/library"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// setup makes a system with the given commands and Proton builds.
func setup(t *testing.T, vulkan bool, commands, protons []string) (*Finder, string) {
	t.Helper()
	bin, dir := t.TempDir(), t.TempDir()
	t.Setenv("PATH", bin)
	t.Setenv("WINEDLLOVERRIDES", "")
	for _, name := range commands {
		require.NoError(t, os.WriteFile(filepath.Join(bin, name), []byte("#!/bin/sh\n"), 0o755))
	}
	for _, name := range protons {
		require.NoError(t, os.MkdirAll(filepath.Join(dir, name), 0o755))
		for _, file := range []string{"proton", "toolmanifest.vdf"} {
			require.NoError(t, os.WriteFile(filepath.Join(dir, name, file), nil, 0o755))
		}
	}
	return &Finder{protonDirs: []string{filepath.Join(dir, "missing"), dir, dir + "/"}, hasVulkan: func() bool { return vulkan }}, dir
}

func names(runners []Runner) []string {
	var out []string
	for _, r := range runners {
		out = append(out, r.Name)
	}
	return out
}

func TestListPutsNewestFirstAndSkipsOtherFolders(t *testing.T) {
	f, dir := setup(t, true, []string{"wine"}, []string{"GE-Proton9-27", "GE-Proton11-19", "GE-Proton11-2"})
	require.NoError(t, os.MkdirAll(filepath.Join(dir, "Some Game"), 0o755))
	require.NoError(t, os.Symlink(filepath.Join(dir, "GE-Proton9-27"), filepath.Join(dir, "same-one")))
	assert.Equal(t, []string{"GE-Proton11-19", "GE-Proton11-2", "GE-Proton9-27", "Wine"}, names(f.List()))
}

func TestDefaultRunner(t *testing.T) {
	both := []string{"wine", "umu-run"}
	for name, test := range map[string]struct {
		vulkan   bool
		commands []string
		protons  []string
		want     string
	}{
		"nothing":              {true, nil, nil, ""},
		"prefers GE-Proton":    {true, both, []string{"UMU-Proton-11.0-2e", "GE-Proton11-19"}, "GE-Proton11-19"},
		"any other Proton":     {true, both, []string{"UMU-Proton-11.0-2e"}, "UMU-Proton-11.0-2e"},
		"no Vulkan":            {false, both, []string{"GE-Proton11-19"}, "wine"},
		"no Vulkan or Wine":    {false, []string{"umu-run"}, []string{"GE-Proton11-19"}, "GE-Proton11-19"},
		"nothing to start it":  {true, []string{"wine"}, []string{"GE-Proton11-19"}, "wine"},
		"only Wine, no Proton": {true, both, nil, "wine"},
	} {
		t.Run(name, func(t *testing.T) {
			f, _ := setup(t, test.vulkan, test.commands, test.protons)
			got := f.Default(f.List())
			if filepath.IsAbs(got) {
				got = filepath.Base(got)
			}
			assert.Equal(t, test.want, got)
		})
	}
}

func TestPrepareWine(t *testing.T) {
	f, _ := setup(t, false, []string{"wine"}, nil)
	prefix := filepath.Join(t.TempDir(), "prefixes", "game")
	launch, err := f.Prepare(library.Game{Prefix: prefix, Env: map[string]string{"WINEDLLOVERRIDES": "dinput8=n,b", "A": "1"}, Dlls: map[string]string{"winhttp": "n,b", "d3d9": ""}})
	require.NoError(t, err)
	assert.Equal(t, "wine", filepath.Base(launch.Command[0]))
	assert.Equal(t, prefix, launch.Env["WINEPREFIX"])
	assert.Equal(t, "dinput8=n,b;d3d9=;winhttp=n,b;winemenubuilder.exe=d", launch.Env["WINEDLLOVERRIDES"])
	assert.Equal(t, "1", launch.Env["A"])
	entries, err := os.ReadDir(prefix)
	require.NoError(t, err)
	assert.Empty(t, entries)
}

func TestPrepareProton(t *testing.T) {
	f, dir := setup(t, false, []string{"umu-run"}, []string{"GE-Proton11-19"})
	g := library.Game{Prefix: filepath.Join(t.TempDir(), "p"), Runner: filepath.Join(dir, "GE-Proton11-19")}
	launch, err := f.Prepare(g)
	require.NoError(t, err)
	assert.Equal(t, "umu-run", filepath.Base(launch.Command[0]))
	assert.Equal(t, g.Runner, launch.Env["PROTONPATH"])
	assert.Equal(t, "umu-default", launch.Env["GAMEID"])
	assert.Equal(t, "0", launch.Env["UMU_RUNTIME_UPDATE"])
	assert.Equal(t, "1", launch.Env["PROTON_USE_WINED3D"])

	f.hasVulkan = func() bool { return true }
	launch, err = f.Prepare(g)
	require.NoError(t, err)
	assert.NotContains(t, launch.Env, "PROTON_USE_WINED3D")
}

func TestPrepareSaysWhatIsMissing(t *testing.T) {
	f, dir := setup(t, true, nil, []string{"GE-Proton11-19"})
	prefix := filepath.Join(t.TempDir(), "p")
	_, err := f.Prepare(library.Game{Prefix: prefix, Runner: "wine"})
	assert.ErrorIs(t, err, ErrNoRunner)
	_, err = f.Prepare(library.Game{Prefix: prefix, Runner: filepath.Join(dir, "GE-Proton11-19")})
	assert.ErrorIs(t, err, ErrNoUmu)
	_, err = f.Prepare(library.Game{Prefix: prefix, Runner: filepath.Join(dir, "GE-Proton8-1")})
	assert.ErrorIs(t, err, ErrNoUmu, "another GE-Proton takes over")
	_, err = f.Prepare(library.Game{Prefix: prefix, Runner: filepath.Join(dir, "Proton-Tkg-1")})
	assert.ErrorContains(t, err, "Proton-Tkg-1 is gone")
	assert.NoDirExists(t, prefix)
}

func TestWineBuildsOfOtherApps(t *testing.T) {
	f, _ := setup(t, false, []string{"wine", "winetricks"}, []string{"GE-Proton11-19"})
	builds := t.TempDir()
	f.wineDirs = []string{builds}
	for name, mode := range map[string]os.FileMode{"wine-ge-8-26-x86_64": 0o755, "lutris-7.2": 0o755, "broken": 0o644} {
		require.NoError(t, os.MkdirAll(filepath.Join(builds, name, "bin"), 0o755))
		require.NoError(t, os.WriteFile(filepath.Join(builds, name, "bin/wine"), nil, mode))
	}
	assert.Equal(t, []string{"GE-Proton11-19", "wine-ge-8-26-x86_64", "lutris-7.2", "Wine"}, names(f.List()))

	build := filepath.Join(builds, "wine-ge-8-26-x86_64")
	g := library.Game{Prefix: filepath.Join(t.TempDir(), "p"), Runner: build}
	launch, err := f.Prepare(g)
	require.NoError(t, err)
	assert.Equal(t, []string{filepath.Join(build, "bin/wine")}, launch.Command)
	assert.Equal(t, filepath.Join(build, "bin/wine"), launch.Env["WINE"])
	assert.Equal(t, filepath.Join(build, "bin/wineserver"), launch.Env["WINESERVER"])
	assert.NotContains(t, launch.Env, "PROTONPATH")
	script, err := f.script(g)
	require.NoError(t, err)
	assert.Equal(t, "winetricks", filepath.Base(script))
	fixes, proton := f.Fixes(g)
	assert.False(t, proton)
	assert.Empty(t, fixes)
}

func TestLatestFollowsTheNewestBuildOfItsProject(t *testing.T) {
	f, dir := setup(t, true, []string{"umu-run"}, []string{"GE-Proton9-27", "GE-Proton10-4", "proton-cachyos-10.0-20250807-slr-x86_64"})
	runners := f.List()
	assert.Equal(t, Latest("GE-Proton"), f.DefaultChoice(runners), "unless another was chosen, the default follows the newest")
	assert.Equal(t, filepath.Join(dir, "GE-Proton10-4"), f.Default(runners))
	latest := library.Game{Runner: Latest("GE-Proton")}
	assert.Equal(t, filepath.Join(dir, "GE-Proton10-4"), f.RunnerOf(latest, runners))
	assert.Equal(t, filepath.Join(dir, "proton-cachyos-10.0-20250807-slr-x86_64"), f.RunnerOf(library.Game{Runner: Latest("Proton-CachyOS")}, runners))

	makeProton(t, dir, "GE-Proton10-12")
	assert.Equal(t, filepath.Join(dir, "GE-Proton10-12"), f.RunnerOf(latest, f.List()), "an update is used without changing the game")

	pinned := library.Game{Runner: filepath.Join(dir, "GE-Proton9-27")}
	assert.Equal(t, pinned.Runner, f.RunnerOf(pinned, f.List()))
	require.NoError(t, os.RemoveAll(pinned.Runner))
	assert.Equal(t, filepath.Join(dir, "GE-Proton10-12"), f.RunnerOf(pinned, f.List()), "a build that is gone gives way to the newest of its project")

	f.setChosen(Latest("Proton-CachyOS"))
	assert.Equal(t, filepath.Join(dir, "proton-cachyos-10.0-20250807-slr-x86_64"), f.RunnerOf(library.Game{}, f.List()))
	assert.Equal(t, f.Default(f.List()), f.RunnerOf(library.Game{Runner: Latest("Nothing-Installed")}, f.List()))
}

func makeProton(t *testing.T, dir, name string) {
	t.Helper()
	require.NoError(t, os.MkdirAll(filepath.Join(dir, name), 0o755))
	for _, file := range []string{"proton", "toolmanifest.vdf"} {
		require.NoError(t, os.WriteFile(filepath.Join(dir, name, file), nil, 0o755))
	}
}

func TestProtonAndWineShareTheWindowsProfile(t *testing.T) {
	t.Setenv("USER", "allan")
	prefix := t.TempDir()
	users := filepath.Join(prefix, "drive_c", "users")
	require.NoError(t, os.MkdirAll(filepath.Join(users, "allan", "Documents"), 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(users, "allan", "Documents", "save.dat"), []byte("level 3"), 0o644))

	require.NoError(t, shareProfile(prefix, true))
	data, err := os.ReadFile(filepath.Join(users, "steamuser", "Documents", "save.dat"))
	require.NoError(t, err)
	assert.Equal(t, "level 3", string(data), "Proton finds what Wine kept")

	require.NoError(t, shareProfile(prefix, true), "once linked it stays")
	require.NoError(t, shareProfile(prefix, false))
	info, err := os.Lstat(filepath.Join(users, "allan"))
	require.NoError(t, err)
	assert.True(t, info.IsDir(), "what was there is left as it is")

	both := t.TempDir()
	for _, name := range []string{"allan", "steamuser"} {
		require.NoError(t, os.MkdirAll(filepath.Join(both, "drive_c", "users", name), 0o755))
	}
	require.NoError(t, shareProfile(both, true))
	require.NoError(t, shareProfile(both, false))
	for _, name := range []string{"allan", "steamuser"} {
		info, err := os.Lstat(filepath.Join(both, "drive_c", "users", name))
		require.NoError(t, err)
		assert.True(t, info.IsDir(), "two profiles are not merged")
	}
}
