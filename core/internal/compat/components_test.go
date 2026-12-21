package compat

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/allanabiud/dux-games/core/internal/library"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const script = `#!/bin/sh
w_metadata()
w_metadata remove_mono settings \
    title_uk="Xyz" \
    title="Remove builtin wine-mono"
w_metadata odd dlls \
    title="Odd ${THING}"
title="Not a component"
w_metadata steam apps \
    title="Steam"
w_metadata corefonts fonts \
    title="MS Arial, Courier, Times fonts" \
    publisher="Microsoft"
w_metadata vcrun2022 dlls \
    title="Visual C++ 2015-2022 libraries (concrt140.dll,mfc140.dll)" \
    publisher="Microsoft"
w_metadata "$1" dlls \
    title="Generated"
`

func TestComponents(t *testing.T) {
	f, dir := setup(t, true, []string{"umu-run", "wine"}, []string{"GE-Proton11-19"})
	proton := filepath.Join(dir, "GE-Proton11-19")
	prefix := filepath.Join(t.TempDir(), "p")
	require.NoError(t, os.MkdirAll(prefix, 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(prefix, "winetricks.log"), []byte("corefonts\nremove_mono\n"), 0o644))

	g := library.Game{Prefix: prefix, Runner: proton}
	_, err := f.Components(g)
	require.ErrorIs(t, err, ErrRunnerHasNone)
	path := filepath.Join(proton, "protonfixes/winetricks")
	require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o755))
	require.NoError(t, os.WriteFile(path, []byte(script), 0o755))
	list, err := f.Components(g)
	require.NoError(t, err)
	assert.Equal(t, []Component{
		{"vcrun2022", "Visual C++ 2015-2022 libraries", "dlls", true, false},
		{"corefonts", "MS Arial, Courier, Times fonts", "fonts", true, true},
		{"odd", "", "dlls", false, false},
		{"remove_mono", "Remove builtin wine-mono", "settings", false, false},
	}, list)

	add := func(g library.Game, names ...string) ([]string, error) {
		launch, err := f.Prepare(g)
		require.NoError(t, err)
		_, err = f.AddComponents(g, &launch, names)
		return launch.Command[1:], err
	}
	args, err := add(g, "corefonts", "vcrun2022", "remove_mono")
	require.NoError(t, err)
	assert.Equal(t, []string{"winetricks", "vcrun2022", "remove_mono"}, args)
	_, err = add(g, "corefonts")
	require.ErrorIs(t, err, ErrNothingToAdd)
	for _, name := range []string{"--self-update", "steam", "../x.verb"} {
		_, err = add(g, name)
		require.ErrorContains(t, err, "does not know")
	}

	g.Runner = Wine
	_, err = add(g, "vcrun2022")
	require.ErrorIs(t, err, ErrNoWinetricks)
	bin := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(bin, "winetricks"), []byte(script), 0o755))
	t.Setenv("PATH", bin+":"+os.Getenv("PATH"))
	args, err = add(g, "vcrun2022")
	require.NoError(t, err)
	assert.Equal(t, []string{"-q", "vcrun2022"}, args)
}
