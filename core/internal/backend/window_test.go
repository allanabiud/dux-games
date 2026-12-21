package backend

import (
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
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
	_, err = b.launch(game.ID, nil)
	require.NoError(t, err)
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

type fakeWeb func(req *http.Request) (int, string)

func (f fakeWeb) RoundTrip(req *http.Request) (*http.Response, error) {
	code, body := f(req)
	return &http.Response{StatusCode: code, Status: http.StatusText(code), Body: io.NopCloser(strings.NewReader(body)), Request: req}, nil
}

func TestDownloadGoesOnWithoutTheWindow(t *testing.T) {
	b := startBackend(t)
	quit := watchQuit(b)
	bin := t.TempDir()
	for _, name := range []string{"python3", "umu-run"} {
		require.NoError(t, os.WriteFile(filepath.Join(bin, name), []byte("#!/bin/sh\n"), 0o755))
	}
	t.Setenv("PATH", bin)
	installing := make(chan struct{})
	b.compat.Client = &http.Client{Transport: fakeWeb(func(req *http.Request) (int, string) {
		switch {
		case strings.Contains(req.URL.Path, "proton-ge-custom"):
			file := `{"name":"%[1]s","size":9,"browser_download_url":"https://example.com/file","digest":"sha256:00"}`
			return http.StatusOK, `[{"tag_name":"GE-Proton9-1","assets":[` + fmt.Sprintf(file, "x86_64.tar.gz") + "," + fmt.Sprintf(file, "aarch64.tar.gz") + `]}]`
		case strings.HasPrefix(req.URL.Path, "/repos"):
			return http.StatusOK, "[]"
		}
		<-installing
		return http.StatusNotFound, ""
	})}
	call(t, b, "runners.install", map[string]any{"name": "GE-Proton9-1"})
	assert.Equal(t, true, call(t, b, "ui.close", nil)["staying"])
	select {
	case <-quit:
		t.Fatal("the app quit during the download")
	case <-time.After(100 * time.Millisecond):
	}
	close(installing)
	select {
	case <-quit:
	case <-time.After(5 * time.Second):
		t.Fatal("the app stayed")
	}
}
