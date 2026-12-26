package backend

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// fakeWine fills a prefix like Wine does, and installs a game when it gets an installer.
const fakeWine = `#!/bin/sh
echo "$*" >> "$WINEPREFIX/calls"
echo "$WINEDLLOVERRIDES" > "$WINEPREFIX/overrides"
case "$1" in
wineboot)
	mkdir -p "$WINEPREFIX/drive_c/users/me"
	ln -s "$HOME/Desktop" "$WINEPREFIX/drive_c/users/me/Desktop"
	touch "$WINEPREFIX/system.reg" ;;
*slow*) exec sleep 60 ;;
*setup*)
	mkdir -p "$WINEPREFIX/drive_c/Fun"
	touch "$WINEPREFIX/drive_c/Fun/Fun.exe" ;;
winecfg) exec sleep 60 ;;
esac
`

func withWine(t *testing.T) (*Backend, string) {
	t.Helper()
	b := startBackend(t)
	bin := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(bin, "wine"), []byte(fakeWine), 0o755))
	t.Setenv("PATH", bin+":/usr/bin:/bin")
	require.NoError(t, b.compat.SetDefault("wine"))
	return b, t.TempDir()
}

func startInstall(t *testing.T, b *Backend, dir, file string) *installation {
	t.Helper()
	path := filepath.Join(dir, file)
	require.NoError(t, os.WriteFile(path, []byte("MZ Inno Setup"), 0o644))
	call(t, b, "install.start", map[string]any{"path": path, "name": "Fun", "dir": filepath.Join(dir, "Fun")})
	return b.setup.get()
}

func waitStage(t *testing.T, b *Backend, stage string) *installation {
	t.Helper()
	require.Eventually(t, func() bool { return b.setup.get().Stage == stage }, 5*time.Second, 10*time.Millisecond)
	return b.setup.get()
}

func TestInstallAndAdd(t *testing.T) {
	b, dir := withWine(t)
	assert.Equal(t, "inno", func() any {
		path := filepath.Join(dir, "setup_fun.exe")
		require.NoError(t, os.WriteFile(path, []byte("MZ Inno Setup"), 0o644))
		return call(t, b, "install.inspect", map[string]any{"path": path})["kind"]
	}())
	startInstall(t, b, dir, "setup_fun.exe")
	done := waitStage(t, b, stageDone)
	calls, err := os.ReadFile(filepath.Join(done.Prefix, "calls"))
	require.NoError(t, err)
	assert.Contains(t, string(calls), "wineboot -i\n"+dir+"/setup_fun.exe /DIR=Z:")
	desktop, err := os.Lstat(filepath.Join(done.Prefix, "drive_c/users/me/Desktop"))
	require.NoError(t, err)
	assert.True(t, desktop.IsDir())
	require.Len(t, done.Choices, 1)

	id := call(t, b, "games.save", map[string]any{"installed": true, "game": map[string]any{
		"name": "Fun", "exec": done.Choices[0].Exec, "platform": "windows", "prefix": done.Prefix, "dlls": map[string]string{"winhttp": "n,b"},
	}})["id"].(string)
	assert.Equal(t, done.ID, id)
	assert.Empty(t, b.library.SharingPrefix(id))
	assert.Nil(t, b.setup.get())
	assert.NoFileExists(t, b.setup.file)
	_, failure := request(t, b, "install.discard", nil)
	assert.NotEmpty(t, failure)
	assert.DirExists(t, done.Prefix)

	call(t, b, "games.tool", map[string]any{"id": id})
	overrides := func() bool {
		data, _ := os.ReadFile(filepath.Join(done.Prefix, "overrides"))
		return string(data) == "winhttp=n,b;winemenubuilder.exe=d\n"
	}
	require.Eventually(t, overrides, 5*time.Second, 10*time.Millisecond)
	for _, method := range []string{"games.tool", "games.launch", "games.remove"} {
		_, failure := request(t, b, method, map[string]any{"id": id})
		assert.Contains(t, failure, "still open", method)
	}
	_, failure = request(t, b, "games.tool", map[string]any{"id": id, "path": "/etc/passwd"})
	assert.Contains(t, failure, "can be run")
	require.NoError(t, b.runner.Stop(toolKey(id), true))
	require.Eventually(t, func() bool { return len(b.runner.Running()) == 0 }, 5*time.Second, 10*time.Millisecond)
}

func TestStoppedInstallCanBeDiscarded(t *testing.T) {
	b, dir := withWine(t)
	started := startInstall(t, b, dir, "slow.exe")
	waitStage(t, b, stageRun)
	_, failure := request(t, b, "install.start", map[string]any{"path": filepath.Join(dir, "slow.exe"), "name": "Other", "dir": dir})
	assert.Contains(t, failure, "other installation")
	_, failure = request(t, b, "install.discard", nil)
	assert.NotEmpty(t, failure)

	call(t, b, "install.stop", nil)
	done := waitStage(t, b, stageDone)
	assert.Empty(t, done.Choices)
	assert.DirExists(t, started.Prefix)
	call(t, b, "install.discard", nil)
	assert.NoDirExists(t, started.Prefix)
	assert.FileExists(t, filepath.Join(dir, "slow.exe"))
	assert.Empty(t, b.library.List())
}

func TestInstallIsRememberedAfterARestart(t *testing.T) {
	file := filepath.Join(t.TempDir(), "install.json")
	newSetup(file, "").set(&installation{ID: "1", Name: "Fun", Stage: stageDone})
	assert.Equal(t, "Fun", newSetup(file, "").get().Name)
	require.NoError(t, os.WriteFile(file, []byte("{"), 0o600))
	assert.Nil(t, newSetup(file, "").get())
}

func TestLinuxInstallerRunsInATerminal(t *testing.T) {
	b, dir := withWine(t)
	bin := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(bin, "foot"), []byte("#!/bin/sh\nshift\nexec \"$@\"\n"), 0o755))
	t.Setenv("PATH", bin+":/usr/bin:/bin")
	t.Setenv("TERMINAL", "foot")
	game := filepath.Join(dir, "Fun")
	script := "#!/bin/sh\nmkdir -p '" + game + "'\nprintf '#!/bin/sh\\n' > '" + game + "/start.sh'\n"
	path := filepath.Join(dir, "fun.sh")
	require.NoError(t, os.WriteFile(path, []byte(script), 0o644))
	call(t, b, "install.start", map[string]any{"path": path, "name": "Fun", "dir": game})
	done := waitStage(t, b, stageDone)
	require.Len(t, done.Choices, 1)
	id := call(t, b, "games.save", map[string]any{"installed": true, "game": map[string]any{"name": "Fun", "exec": done.Choices[0].Exec}})["id"].(string)
	saved, err := b.library.Get(id)
	require.NoError(t, err)
	assert.Empty(t, saved.Prefix)

	program := filepath.Join(dir, "fun.run")
	require.NoError(t, os.WriteFile(program, []byte("\x7fELF\x02\x01\x01\x00\x00\x00\x00\x00"), 0o644))
	params := map[string]any{"path": program, "name": "Fun", "dir": filepath.Join(dir, "Other")}
	assert.Equal(t, true, call(t, b, "install.start", params)["needsExecutable"])
	assert.Nil(t, b.setup.get())
}

func TestUnfinishedUnpackingIsDropped(t *testing.T) {
	b, dir := withWine(t)
	game := filepath.Join(dir, "Fun")
	require.NoError(t, os.MkdirAll(game+".dgames-part/data", 0o755))
	b.setup.set(&installation{ID: "1", Name: "Fun", Stage: stageUnpack, Dir: game})
	assert.True(t, b.staysHidden())
	b.resumeSetup()
	assert.Nil(t, b.setup.get())
	assert.NoDirExists(t, game+".dgames-part")
}
