package runner

import (
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/allanabiud/dux-games/core/internal/library"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestMain(m *testing.M) {
	MaybeFollowAndExit()
	os.Exit(m.Run())
}

func setup(t *testing.T, body string, mode os.FileMode) (*Runner, library.Game, chan string) {
	t.Helper()
	dir := t.TempDir()
	exe := filepath.Join(dir, "game")
	require.NoError(t, os.WriteFile(exe, []byte(body), mode))
	ended := make(chan string, 1)
	r := New(dir, func(id string, _ int64, done bool) {
		if done {
			ended <- id
		}
	})
	return r, library.Game{ID: "g", Name: "g", Exec: exe, Dir: dir}, ended
}

func waitEnd(t *testing.T, ended chan string) {
	t.Helper()
	select {
	case <-ended:
	case <-time.After(10 * time.Second):
		t.Fatal("the game never ended")
	}
}

func TestLaunchPassesArgsEnvAndFolder(t *testing.T) {
	t.Setenv("DGAMES_SOCKET", "secret")
	r, g, ended := setup(t, "#!/bin/sh\necho \"$1|$MODE|$DGAMES_SOCKET|$(pwd)\"\n", 0o755)
	r.SaveLogs = func() bool { return true }
	g.Args, g.Env = `"two words"`, map[string]string{"MODE": "fast"}
	require.NoError(t, r.Launch(g))
	waitEnd(t, ended)
	logs, _ := filepath.Glob(filepath.Join(r.LogDirs()["g"], "*"))
	require.Len(t, logs, 1)
	out, err := os.ReadFile(logs[0])
	require.NoError(t, err)
	assert.Equal(t, g.Exec+" two words\n\ntwo words|fast||"+g.Dir+"\n", string(out))
}

func TestFollowsAGameItsLauncherLeavesBehind(t *testing.T) {
	r, g, ended := setup(t, "#!/bin/sh\nsleep 60 &\n", 0o755)
	require.NoError(t, r.Launch(g))
	time.Sleep(300 * time.Millisecond)
	assert.Contains(t, r.Running(), "g")
	assert.ErrorIs(t, r.Launch(g), ErrRunning)
	require.NoError(t, r.Stop("g", false))
	waitEnd(t, ended)
	assert.Empty(t, r.Running())
	assert.ErrorIs(t, r.Stop("g", false), ErrNotRunning)
}

func TestScriptWithoutShebangAndFileWithoutExecBit(t *testing.T) {
	r, g, ended := setup(t, "exit 0\n", 0o755)
	require.NoError(t, r.Launch(g))
	waitEnd(t, ended)
	require.NoError(t, os.Chmod(g.Exec, 0o644))
	assert.ErrorIs(t, r.Launch(g), ErrNotExecutable)
}

func TestFollowsAGameThatDetaches(t *testing.T) {
	r, g, ended := setup(t, "#!/bin/sh\nsetsid -f sleep 60\n", 0o755)
	require.NoError(t, r.Launch(g))
	time.Sleep(300 * time.Millisecond)
	assert.Contains(t, r.Running(), "g")
	require.NoError(t, r.Stop("g", false))
	waitEnd(t, ended)
}

func TestForceStopsAGameThatRefuses(t *testing.T) {
	r, g, ended := setup(t, "#!/bin/sh\ntrap '' TERM\nwhile :; do sleep 0.1; done\n", 0o755)
	require.NoError(t, r.Launch(g))
	time.Sleep(200 * time.Millisecond)
	require.NoError(t, r.Stop("g", false))
	time.Sleep(300 * time.Millisecond)
	assert.Contains(t, r.Running(), "g")
	require.NoError(t, r.Stop("g", true))
	waitEnd(t, ended)
}

func TestLaunchReportsWhyAGameCannotStart(t *testing.T) {
	r, g, _ := setup(t, "#!/no/such/interpreter\n", 0o755)
	assert.ErrorContains(t, r.Launch(g), "cannot start g")
	assert.Empty(t, r.Running())
}

func TestStatFieldsSkipTheName(t *testing.T) {
	assert.Equal(t, []string{"Z", "1", "777"}, statFields("4242 (a (odd) name) Z 1 777"))
}

func TestLogsAreOffUnlessWantedAndOldOnesGo(t *testing.T) {
	r, g, ended := setup(t, "#!/bin/sh\necho hello\n", 0o755)
	require.NoError(t, r.Launch(g))
	waitEnd(t, ended)
	assert.Empty(t, r.LogDirs())

	r.SaveLogs = func() bool { return true }
	for range keptLogs + 2 {
		require.NoError(t, r.Launch(g))
		waitEnd(t, ended)
	}
	first := r.LogDirs()["g"]
	logs, _ := filepath.Glob(filepath.Join(first, "*"))
	assert.Len(t, logs, keptLogs)

	g.Name = "Renamed"
	require.NoError(t, r.Launch(g))
	waitEnd(t, ended)
	assert.Equal(t, map[string]string{"g": first}, r.LogDirs())
	require.NoError(t, r.RemoveLogs("g"))
	assert.NoDirExists(t, first)
}

func TestLogsStopAtTheirLimit(t *testing.T) {
	path := filepath.Join(t.TempDir(), "game.log")
	log, err := os.Create(path)
	require.NoError(t, err)
	t.Cleanup(func() { _ = log.Close() })
	_, err = log.WriteString("dgames play\n\n")
	require.NoError(t, err)

	out, closeLog, err := capLog(log, 100)
	require.NoError(t, err)
	_, err = out.WriteString(strings.Repeat("x", 500))
	require.NoError(t, err)
	closeLog()
	data, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.Equal(t, "dgames play\n\n"+strings.Repeat("x", 87)+"\n[413 more bytes left out after 0 MB]\n", string(data))

	out, closeLog, err = capLog(log, 100)
	require.NoError(t, err)
	kept, err := syscall.Dup(int(out.Fd()))
	require.NoError(t, err)
	t.Cleanup(func() { _ = syscall.Close(kept) })
	started := time.Now()
	closeLog()
	assert.Less(t, time.Since(started), logDrainLimit+time.Second, "a process that keeps the pipe does not hold up the end")

	null, err := os.Open(os.DevNull)
	require.NoError(t, err)
	t.Cleanup(func() { _ = null.Close() })
	out, _, err = capLog(null, 100)
	require.NoError(t, err)
	assert.Same(t, null, out, "only files are capped")
}

func TestRanIsHowLongTheRunLasted(t *testing.T) {
	r, g, ended := setup(t, "#!/bin/sh\nsleep 1\n", 0o755)
	assert.Zero(t, r.Ran("g"))
	require.NoError(t, r.Launch(g))
	waitEnd(t, ended)
	assert.InDelta(t, time.Second, r.Ran("g"), float64(900*time.Millisecond))
}
