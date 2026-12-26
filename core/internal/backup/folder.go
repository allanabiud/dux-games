package backup

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

const (
	filePrefix = "dux-games-"
	autoMark   = "-auto"
	manualMark = "-manual"
	stampForm  = "2006-01-02-150405"
)

// File is a backup in the backup folder.
type File struct {
	Name    string    `json:"name"`
	Path    string    `json:"path"`
	Created time.Time `json:"created"`
	Size    int64     `json:"size"`
	App     bool      `json:"app"`
	Saves   bool      `json:"saves"`
	// Auto is set for the ones made by themselves, which are the only ones taken away to keep a number of them.
	Auto bool `json:"auto"`
}

// Name is the file a backup made now goes in, such as dux-games-auto-2026-12-25-210400-everything.zip. Whether it was
// made by itself comes first, so the two kinds sort apart in a file manager.
func Name(parts Parts, auto bool, now time.Time) string {
	kind := "everything"
	switch {
	case !parts.Saves:
		kind = "app"
	case !parts.App:
		kind = "saves"
	}
	mark := manualMark
	if auto {
		mark = autoMark
	}
	return filePrefix + mark[1:] + "-" + now.Format(stampForm) + "-" + kind + ".zip"
}

// List gives the backups in dir, the newest first. Other files are left out.
func List(dir string) ([]File, error) {
	entries, err := os.ReadDir(dir)
	if errors.Is(err, os.ErrNotExist) {
		return []File{}, nil
	}
	if err != nil {
		return nil, err
	}
	files := []File{}
	for _, entry := range entries {
		name := entry.Name()
		if !entry.Type().IsRegular() || !strings.HasSuffix(name, ".zip") || strings.HasPrefix(name, ".") {
			continue
		}
		path := filepath.Join(dir, name)
		parts, created, err := Inspect(path)
		if err != nil {
			continue
		}
		info, err := entry.Info()
		if err != nil {
			continue
		}
		auto := strings.HasPrefix(name, filePrefix) && strings.Contains(name, autoMark+"-")
		files = append(files, File{Name: name, Path: path, Created: created, Size: info.Size(), App: parts.App, Saves: parts.Saves, Auto: auto})
	}
	slices.SortFunc(files, func(a, b File) int { return b.Created.Compare(a.Created) })
	return files, nil
}

// Prune keeps the newest automatic backups in dir. The ones made by hand stay.
func Prune(dir string, keep int) error {
	files, err := List(dir)
	if err != nil {
		return err
	}
	kept := 0
	var errs []error
	for _, f := range files {
		if !f.Auto {
			continue
		}
		kept++
		if kept > max(1, keep) {
			errs = append(errs, os.Remove(f.Path))
		}
	}
	return errors.Join(errs...)
}

// Due is whether an automatic backup is wanted: none was made within every.
func Due(dir string, every time.Duration, now time.Time) (bool, error) {
	files, err := List(dir)
	if err != nil {
		return false, err
	}
	for _, f := range files {
		if f.Auto {
			return now.Sub(f.Created) >= every, nil
		}
	}
	return true, nil
}

// Delete removes a backup from dir, and nothing else.
func Delete(dir, name string) error {
	path := filepath.Join(dir, filepath.Base(name))
	if _, _, err := Inspect(path); err != nil {
		return err
	}
	return os.Remove(path)
}
