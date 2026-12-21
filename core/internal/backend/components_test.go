package backend

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// fakeWinetricks waits for a file named go before it ends the second component.
const fakeWinetricks = `#!/bin/sh
w_metadata() { :; }
w_metadata first dlls \
	title="First"
w_metadata second dlls \
	title="Second"
w_metadata bad dlls \
	title="Bad"
shift
for verb; do
	[ $verb = bad ] && echo "sha256sum mismatch!" && exit 1
	if [ $verb = second ]; then
		printf '  %% Total    %% Received\n                Dload\n\r  45 24.3M   45 11.1M    0     0  1200k      0  0:00:20 --:--:-- --:--:-- 1200k'
		while ! [ -e "$WINEPREFIX/go" ]; do sleep 0.05; done
	fi
	echo $verb >> "$WINEPREFIX/winetricks.log"
done
`

func TestAddComponents(t *testing.T) {
	b, dir := withWine(t)
	bin := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(bin, "winetricks"), []byte(fakeWinetricks), 0o755))
	t.Setenv("PATH", bin+":"+os.Getenv("PATH"))
	exe := filepath.Join(dir, "Game.exe")
	require.NoError(t, os.WriteFile(exe, []byte("MZ"), 0o644))
	id := call(t, b, "games.save", map[string]any{"game": map[string]any{"name": "Game", "exec": exe, "platform": "windows"}})["id"].(string)
	game, err := b.library.Get(id)
	require.NoError(t, err)
	require.NoError(t, os.MkdirAll(game.Prefix, 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(game.Prefix, "winetricks.log"), []byte("bad_old\n"), 0o644))

	state := func() addition {
		b.adding.mu.Lock()
		defer b.adding.mu.Unlock()
		return *b.adding.current
	}
	until := func(want func(addition) bool) addition {
		t.Helper()
		require.Eventually(t, func() bool { return want(state()) }, 5*time.Second, 20*time.Millisecond)
		return state()
	}
	add := func(names ...string) { call(t, b, "games.addComponents", map[string]any{"id": id, "names": names}) }

	add("first", "second")
	now := until(func(a addition) bool { return a.Percent == 45 })
	assert.Equal(t, []string{"first"}, now.Done)
	assert.Equal(t, phaseDownload, now.Phase)
	_, failure := request(t, b, "games.addComponents", map[string]any{"id": id, "names": []string{"bad"}})
	assert.Contains(t, failure, "still")
	require.NoError(t, os.WriteFile(filepath.Join(game.Prefix, "go"), nil, 0o644))
	now = until(func(a addition) bool { return !a.active() })
	assert.Equal(t, []string{"first", "second"}, now.Done)
	assert.Empty(t, now.Output)
	assert.NoFileExists(t, now.output)

	add("bad")
	now = until(func(a addition) bool { return !a.active() })
	assert.Empty(t, now.Done)
	assert.Equal(t, []string{"sha256sum mismatch!"}, now.Output)
}

func TestReadPhase(t *testing.T) {
	for output, want := range map[string]struct {
		phase   string
		percent int
	}{
		"":                                        {phaseInstall, 0},
		"Executing load_x":                        {phaseInstall, 0},
		"  % Total    % Received":                 {phaseDownload, 0},
		"\r  0  193k    0     0    0  ":           {phaseDownload, 0},
		"\r  7 1048M    7  80M    0     0  1k 0":  {phaseDownload, 7},
		"\r100  193k  100  193k    0     0 113k":  {phaseInstall, 0},
		"\r  7 1048M    7  80M    0  0 \nrunning": {phaseInstall, 0},
	} {
		phase, percent := readPhase(output)
		assert.Equal(t, want.phase, phase, output)
		assert.Equal(t, want.percent, percent, output)
	}
}
