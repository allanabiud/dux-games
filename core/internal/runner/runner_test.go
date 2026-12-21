package runner

import (
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"

	"github.com/allanabiud/dux-games/core/internal/library"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func setup(t *testing.T, body string, mode os.FileMode) (*Runner, library.Game, chan string) {
	t.Helper()
	dir := t.TempDir()
	exe := filepath.Join(dir, "game")
	require.NoError(t, os.WriteFile(exe, []byte(body), mode))
	ended := make(chan string, 1)
	r := New(filepath.Join(dir, "logs"), func(id string, _ int64, done bool) {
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
	g.Args, g.Env = `"two words"`, map[string]string{"MODE": "fast"}
	require.NoError(t, r.Launch(g))
	waitEnd(t, ended)
	out, err := os.ReadFile(filepath.Join(r.logDir, "g.log"))
	require.NoError(t, err)
	assert.Equal(t, "two words|fast||"+g.Dir+"\n", string(out))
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

func TestParseStat(t *testing.T) {
	state, group, ok := parseStat("4242 (a (odd) name) Z 1 777 777 0 -1")
	require.True(t, ok)
	require.Equal(t, "Z", state)
	require.Equal(t, 777, group)

	_, _, ok = parseStat("")
	require.False(t, ok)
}

func TestLiveGroupIsNotTakenForZombies(t *testing.T) {
	require.False(t, onlyZombies(syscall.Getpgrp()))
}
