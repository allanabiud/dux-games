package backend

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestPruneCacheKeepsRecentPictures(t *testing.T) {
	dir := t.TempDir()
	now := time.Now()
	old, recent := filepath.Join(dir, "old.jpg"), filepath.Join(dir, "recent.jpg")
	require.NoError(t, os.WriteFile(old, nil, 0o600))
	require.NoError(t, os.WriteFile(recent, nil, 0o600))
	require.NoError(t, os.Chtimes(old, now, now.Add(-2*cacheAge)))

	pruneCache(dir, now)
	require.NoFileExists(t, old)
	require.FileExists(t, recent)

	pruneCache(filepath.Join(dir, "missing"), now)
}
