package scan

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func put(t *testing.T, root string, files map[string]string) {
	t.Helper()
	for name, body := range files {
		path := filepath.Join(root, name)
		require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o755))
		require.NoError(t, os.WriteFile(path, []byte(body), 0o755))
	}
}

const (
	sh  = "#!/bin/sh\n"
	bin = "\x7fELF...."
	exe = "MZ......"
)

func TestFolderPicksTheLauncher(t *testing.T) {
	root := t.TempDir()
	put(t, root, map[string]string{
		"gog-game/start.sh":            sh,
		"gog-game/uninstall-Game.sh":   sh,
		"gog-game/gameinfo":            "The GOG Game\n1.0\n",
		"gog-game/game/Game.x86_64":    bin,
		"gog-game/support/icon.png":    "png",
		"celeste/Celeste":              sh,
		"celeste/Celeste.exe":          exe,
		"celeste/Celeste.bin.x86_64":   bin,
		"celeste/Celeste.bin.x86":      bin,
		"limbo/limbo":                  bin,
		"limbo/libSDL2-2.0.so.0":       bin,
		"unity/Thing.x86_64":           bin,
		"unity/Thing_Data/tool":        bin,
		"windows-only/Game.exe":        exe,
		"nested/game/start.sh":         sh,
		"bare/start":                   sh,
		"terraria/TerrariaServer":      bin,
		"terraria/Terraria.bin.x86_64": bin,
		"Some_Game.AppImage":           bin,
		"notes.txt":                    "hi",
	})
	found, err := Folder(root)
	require.NoError(t, err)
	got := map[string]string{}
	for _, f := range found {
		rel, _ := filepath.Rel(root, f.Exec)
		got[f.Name] = rel
		assert.Contains(t, f.Alternatives, f.Exec)
	}
	assert.Equal(t, map[string]string{
		"The GOG Game": "gog-game/start.sh",
		"Celeste":      "celeste/Celeste",
		"Limbo":        "limbo/limbo",
		"Unity":        "unity/Thing.x86_64",
		"Nested":       "nested/game/start.sh",
		"Bare":         "bare/start",
		"Terraria":     "terraria/Terraria.bin.x86_64",
		"Some Game":    "Some_Game.AppImage",
	}, got)
}

func TestFolderAcceptsAGameItself(t *testing.T) {
	root := filepath.Join(t.TempDir(), "super-meat-boy")
	put(t, root, map[string]string{"start.bash": "#!/bin/bash\n", "game/data": "x"})
	found, err := Folder(root)
	require.NoError(t, err)
	require.Len(t, found, 1)
	assert.Equal(t, "Super Meat Boy", found[0].Name)
}
