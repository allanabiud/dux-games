package backend

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestReadLogGoesOnWhereItStopped(t *testing.T) {
	path := filepath.Join(t.TempDir(), "a.log")
	require.NoError(t, os.WriteFile(path, []byte("one\n"), 0o600))

	text, start, end, err := readLog(path, "", -1)
	require.NoError(t, err)
	assert.Equal(t, "one\n", text)
	assert.Zero(t, start)

	f, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0)
	require.NoError(t, err)
	_, _ = f.WriteString("two\n")
	require.NoError(t, f.Close())
	text, start, end, err = readLog(path, path, end)
	require.NoError(t, err)
	assert.Equal(t, "two\n", text)
	assert.Equal(t, int64(-1), start, "it went on")
	assert.Equal(t, int64(8), end)

	other := filepath.Join(t.TempDir(), "b.log")
	require.NoError(t, os.WriteFile(other, []byte(strings.Repeat("x", logChunk+10)), 0o600))
	text, start, _, err = readLog(other, path, end)
	require.NoError(t, err)
	assert.Equal(t, int64(10), start, "a new run starts near its end")
	assert.Len(t, text, logChunk)
}

func TestLogOfAGameWithout(t *testing.T) {
	b := startBackend(t)
	_, failure := request(t, b, "games.log", map[string]any{"id": "nothing"})
	assert.Equal(t, errNoLog.Error(), failure)
}
