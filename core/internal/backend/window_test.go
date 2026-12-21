package backend

import (
	"testing"
	"time"

	"github.com/allanabiud/dux-games/core/internal/library"
	"github.com/duxlabs-dev/dux-go/ipc"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// closeDuringGame leaves a game running with the window closed and a UI host waiting.
func closeDuringGame(t *testing.T, b *Backend, reopen bool) (string, chan any) {
	t.Helper()
	_, exe := makeGame(t, 0o755)
	game, err := b.library.Save(library.Game{Name: "Game", Exec: exe})
	require.NoError(t, err)
	require.NoError(t, b.launch(game.ID))
	assert.Equal(t, true, call(t, b, "ui.close", map[string]any{"reopen": reopen})["staying"])

	client, err := ipc.Dial(b.SocketPath())
	require.NoError(t, err)
	t.Cleanup(func() { client.Close() })
	opened := make(chan any, 1)
	go func() {
		if resp, err := client.Call(ipc.Request{ID: 1, Method: "ui.wait"}); err == nil && resp.Result != nil {
			opened <- (*resp.Result).(map[string]any)["selected"]
		}
	}()
	return game.ID, opened
}

func watchQuit(b *Backend) chan struct{} {
	quit := make(chan struct{}, 4)
	b.quit = func() { quit <- struct{}{} }
	return quit
}

func TestWindowReopensAfterTheGame(t *testing.T) {
	b := startBackend(t)
	quit := watchQuit(b)
	id, opened := closeDuringGame(t, b, true)
	call(t, b, "games.stop", map[string]any{"id": id, "force": true})
	select {
	case selected := <-opened:
		assert.Equal(t, id, selected)
	case <-quit:
		t.Fatal("the app quit")
	case <-time.After(5 * time.Second):
		t.Fatal("the window stayed closed")
	}
}

func TestAppQuitsAfterTheGameWhenTheWindowWasClosed(t *testing.T) {
	b := startBackend(t)
	quit := watchQuit(b)
	id, opened := closeDuringGame(t, b, false)
	call(t, b, "games.stop", map[string]any{"id": id, "force": true})
	select {
	case <-quit:
	case <-opened:
		t.Fatal("the window opened")
	case <-time.After(5 * time.Second):
		t.Fatal("the app stayed")
	}
}

func TestShowReopensTheWindowDuringAGame(t *testing.T) {
	b := startBackend(t)
	watchQuit(b)
	id, opened := closeDuringGame(t, b, true)
	call(t, b, "ui.show", nil)
	select {
	case selected := <-opened:
		assert.Empty(t, selected)
	case <-time.After(5 * time.Second):
		t.Fatal("the window stayed closed")
	}
	require.NoError(t, b.runner.Stop(id, true))
}

func TestRecentlyPlayedIsNewestFirstWithoutHiddenOrUnplayed(t *testing.T) {
	recent := recentlyPlayed([]library.Game{
		{ID: "old", LastPlayed: 1}, {ID: "never"}, {ID: "new", LastPlayed: 3}, {ID: "hidden", LastPlayed: 4, Hidden: true},
	})
	require.Len(t, recent, 2)
	assert.Equal(t, []string{"new", "old"}, []string{recent[0].ID, recent[1].ID})
}
