package runner

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/allanabiud/dux-games/core/internal/library"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// launcherScript hands the game to a process of its own and is gone, like a launcher that was open already.
func launcherScript(t *testing.T, seconds string) (launcher, process string) {
	t.Helper()
	dir := t.TempDir()
	game := filepath.Join(dir, "the-game")
	require.NoError(t, os.WriteFile(game, []byte("#!/bin/sh\nsleep "+seconds+" & wait\n"), 0o755))
	launcher = filepath.Join(dir, "launcher")
	require.NoError(t, os.WriteFile(launcher, []byte("#!/bin/sh\n(sleep 1.5; setsid "+game+" play) >/dev/null 2>&1 &\n"), 0o755))
	return launcher, game + " play"
}

type ending struct {
	seconds int64
	ended   bool
}

func TestFollowsAGameAnotherLauncherStarts(t *testing.T) {
	ends := make(chan ending, 8)
	r := New(t.TempDir(), func(_ string, seconds int64, ended bool) { ends <- ending{seconds, ended} })
	launcher, process := launcherScript(t, "3")
	begun := time.Now()
	require.NoError(t, r.RunThrough(library.Game{ID: "a", Name: "A"}, []string{launcher}, process))
	end := <-ends
	assert.True(t, end.ended)
	assert.Greater(t, time.Since(begun), 4*time.Second)
	assert.LessOrEqual(t, end.seconds, int64(3), "the wait is not time played")
	assert.GreaterOrEqual(t, end.seconds, int64(1))
}

func TestStopsAGameAnotherLauncherStarted(t *testing.T) {
	ends := make(chan ending, 8)
	r := New(t.TempDir(), func(_ string, seconds int64, ended bool) { ends <- ending{seconds, ended} })
	launcher, process := launcherScript(t, "60")
	require.NoError(t, r.RunThrough(library.Game{ID: "a", Name: "A"}, []string{launcher}, process))
	time.Sleep(3500 * time.Millisecond)
	require.NoError(t, r.Stop("a", false))
	select {
	case <-ends:
	case <-time.After(5 * time.Second):
		t.Fatal("the game was not stopped")
	}
}

func TestReportsALauncherThatIsMissing(t *testing.T) {
	r := New(t.TempDir(), func(string, int64, bool) {})
	assert.Error(t, r.RunThrough(library.Game{ID: "a", Name: "A"}, []string{"/nowhere/launcher"}, "x"))
	assert.Empty(t, r.Running())
}
