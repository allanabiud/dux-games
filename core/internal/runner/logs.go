package runner

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/allanabiud/dux-games/core/internal/library"
)

const (
	keptLogs = 2
	logExt   = ".log"
)

// newLog starts the log of one run, and drops the oldest ones.
func (r *Runner) newLog(g library.Game, argv []string) (*os.File, error) {
	dir := r.LogDirs()[g.ID]
	if dir == "" {
		dir = filepath.Join(r.logDir, library.FolderName(&g))
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	// The names sort by time.
	if old, _ := filepath.Glob(filepath.Join(dir, "*"+logExt)); len(old) >= keptLogs {
		for _, path := range old[:len(old)-keptLogs+1] {
			_ = os.Remove(path)
		}
	}
	out, err := os.OpenFile(filepath.Join(dir, time.Now().Format("2006-01-02_15-04-05.000")+logExt), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return nil, err
	}
	_, _ = fmt.Fprintf(out, "%s\n\n", strings.Join(argv, " "))
	return out, nil
}

// LogDirs maps the games that have logs to where these are.
func (r *Runner) LogDirs() map[string]string {
	dirs := map[string]string{}
	entries, _ := os.ReadDir(r.logDir)
	for _, entry := range entries {
		if i := strings.LastIndex(entry.Name(), "-"); entry.IsDir() && i >= 0 {
			dirs[entry.Name()[i+1:]] = filepath.Join(r.logDir, entry.Name())
		}
	}
	return dirs
}

func (r *Runner) RemoveLogs(id string) error {
	if dir := r.LogDirs()[id]; dir != "" {
		return os.RemoveAll(dir)
	}
	return nil
}

// LatestLog is the log of the game's last or current run, or empty when it has none.
func (r *Runner) LatestLog(id string) string {
	dir := r.LogDirs()[id]
	if dir == "" {
		return ""
	}
	logs, _ := filepath.Glob(filepath.Join(dir, "*"+logExt))
	if len(logs) == 0 {
		return ""
	}
	return logs[len(logs)-1]
}
