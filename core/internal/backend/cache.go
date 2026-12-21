package backend

import (
	"os"
	"path/filepath"
	"time"
)

const cacheAge = 30 * 24 * time.Hour

// pruneCache drops the scaled-down pictures the UI made long ago. Those still in use are made again.
func pruneCache(dir string, now time.Time) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	for _, entry := range entries {
		info, err := entry.Info()
		if err == nil && info.Mode().IsRegular() && now.Sub(info.ModTime()) > cacheAge {
			_ = os.Remove(filepath.Join(dir, entry.Name()))
		}
	}
}
