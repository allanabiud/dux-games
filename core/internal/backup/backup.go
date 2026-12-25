// Package backup keeps the library, its artwork and the app's settings in one zip file, and puts them back.
package backup

import (
	"archive/zip"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"

	"github.com/duxlabs-dev/dux-go/atomicfile"

	"github.com/allanabiud/dux-games/core/internal/library"
)

const (
	manifestName  = "dux-games-backup.json"
	formatVersion = 1
	appName       = "dgames"
	// Far more than any library's artwork, and a stop for a file that unpacks without end.
	maxUnpacked = 4 << 30
)

// The SteamGridDB key stays out, since a backup may be passed on.
var configFiles = []string{"ui-settings.json", "default-runner"}

// dataDirs are the folders of the data that come along: the artwork, which a restore replaces, and the backups of
// saves, which it only adds to, as newer ones may have been made since.
var dataDirs = []string{"art", savesDir}

const savesDir = "saves"

var ErrNotBackup = errors.New("this is not a Dux Games backup")

// Dirs are the app's own folders.
type Dirs struct {
	Data   string
	Config string
}

type manifest struct {
	App     string    `json:"app"`
	Version int       `json:"version"`
	Created time.Time `json:"created"`
	// Data is the folder the artwork was in, which the library names.
	Data string `json:"data"`
}

// Create writes the backup to path, replacing it only once the whole file is written.
func Create(dest string, d Dirs, now time.Time) (err error) {
	tmp, err := os.CreateTemp(filepath.Dir(dest), ".dgames-backup-*")
	if err != nil {
		return err
	}
	defer func() {
		if err != nil {
			_ = os.Remove(tmp.Name())
		}
	}()
	zw := zip.NewWriter(tmp)
	if err := write(zw, d, now); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := zw.Close(); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), dest)
}

func write(zw *zip.Writer, d Dirs, now time.Time) error {
	data, err := json.Marshal(manifest{App: appName, Version: formatVersion, Created: now.UTC(), Data: d.Data})
	if err != nil {
		return err
	}
	if err := addBytes(zw, manifestName, data); err != nil {
		return err
	}
	if err := addFile(zw, "data/library.json", filepath.Join(d.Data, "library.json")); err != nil {
		return err
	}
	for _, name := range configFiles {
		if err := addFile(zw, "config/"+name, filepath.Join(d.Config, name)); err != nil {
			return err
		}
	}
	for _, name := range dataDirs {
		if err := addDir(zw, d.Data, name); err != nil {
			return err
		}
	}
	return nil
}

func addDir(zw *zip.Writer, data, name string) error {
	root := filepath.Join(data, name)
	return filepath.WalkDir(root, func(p string, entry fs.DirEntry, err error) error {
		switch {
		case errors.Is(err, fs.ErrNotExist) && p == root:
			return fs.SkipAll
		case err != nil:
			return err
		case !entry.Type().IsRegular() || strings.HasPrefix(entry.Name(), "."):
			return nil
		}
		rel, err := filepath.Rel(data, p)
		if err != nil {
			return err
		}
		return addFile(zw, "data/"+filepath.ToSlash(rel), p)
	})
}

func addBytes(zw *zip.Writer, name string, data []byte) error {
	w, err := zw.Create(name)
	if err != nil {
		return err
	}
	_, err = w.Write(data)
	return err
}

// addFile leaves out a file that is not there. Pictures are stored as they are, since they do not shrink.
func addFile(zw *zip.Writer, name, src string) error {
	f, err := os.Open(src)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	defer f.Close()
	method := zip.Deflate
	switch strings.ToLower(path.Ext(name)) {
	case ".png", ".jpg", ".jpeg", ".webp", ".ico":
		method = zip.Store
	}
	w, err := zw.CreateHeader(&zip.FileHeader{Name: name, Method: method})
	if err != nil {
		return err
	}
	_, err = io.Copy(w, f)
	return err
}

// Restore replaces the library, its artwork and the settings with the backup's, and returns how many games it has.
func Restore(src string, d Dirs) (int, error) {
	zr, err := zip.OpenReader(src)
	if err != nil {
		return 0, ErrNotBackup
	}
	defer zr.Close()
	m, err := readManifest(&zr.Reader)
	if err != nil {
		return 0, err
	}
	if err := os.MkdirAll(d.Data, 0o700); err != nil {
		return 0, err
	}
	stage, err := os.MkdirTemp(d.Data, ".restore-")
	if err != nil {
		return 0, err
	}
	defer func() { _ = os.RemoveAll(stage) }()
	if err := unpack(&zr.Reader, stage); err != nil {
		return 0, err
	}
	if _, err := os.Stat(filepath.Join(stage, "data", "library.json")); err != nil {
		return 0, ErrNotBackup
	}
	restored, err := library.Open(filepath.Join(stage, "data"))
	if err != nil {
		return 0, fmt.Errorf("the backup's library cannot be read: %w", err)
	}
	if m.Data != "" && m.Data != d.Data {
		if err := restored.MoveArt(m.Data, d.Data); err != nil {
			return 0, err
		}
	}
	if err := swap(stage, d); err != nil {
		return 0, err
	}
	return len(restored.List()), nil
}

func readManifest(zr *zip.Reader) (manifest, error) {
	var m manifest
	f, err := zr.Open(manifestName)
	if err != nil {
		return m, ErrNotBackup
	}
	defer f.Close()
	if err := json.NewDecoder(io.LimitReader(f, 1<<16)).Decode(&m); err != nil || m.App != appName {
		return m, ErrNotBackup
	}
	if m.Version > formatVersion {
		return m, errors.New("this backup was made by a newer version of Dux Games")
	}
	return m, nil
}

// unpack takes only what a backup holds, each file inside dir.
func unpack(zr *zip.Reader, dir string) error {
	var left int64 = maxUnpacked
	for _, f := range zr.File {
		name := f.Name
		switch {
		case name == manifestName || strings.HasSuffix(name, "/"):
			continue
		case !filepath.IsLocal(filepath.FromSlash(name)):
			return fmt.Errorf("%s: %w", name, ErrNotBackup)
		case !wanted(name):
			continue
		case !f.Mode().IsRegular():
			return fmt.Errorf("%s: %w", name, ErrNotBackup)
		}
		n, err := unpackFile(f, filepath.Join(dir, filepath.FromSlash(name)), left)
		if err != nil {
			return err
		}
		left -= n
	}
	return nil
}

func wanted(name string) bool {
	switch {
	case name == "data/library.json":
		return true
	case strings.HasPrefix(name, "data/art/"), strings.HasPrefix(name, "data/saves/"):
		return true
	case strings.HasPrefix(name, "config/"):
		for _, kept := range configFiles {
			if name == "config/"+kept {
				return true
			}
		}
	}
	return false
}

func unpackFile(f *zip.File, dest string, left int64) (int64, error) {
	if err := os.MkdirAll(filepath.Dir(dest), 0o700); err != nil {
		return 0, err
	}
	r, err := f.Open()
	if err != nil {
		return 0, err
	}
	defer r.Close()
	out, err := os.OpenFile(dest, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return 0, err
	}
	n, err := io.Copy(out, io.LimitReader(r, left+1))
	if cerr := out.Close(); err == nil {
		err = cerr
	}
	if err == nil && n > left {
		err = errors.New("the backup unpacks to more than it can hold")
	}
	return n, err
}

// swap puts the unpacked files in place: the folders first, so the library never names pictures that are not there yet.
func swap(stage string, d Dirs) error {
	if err := swapDir(stage, d.Data, "art"); err != nil {
		return err
	}
	if err := mergeDir(filepath.Join(stage, "data", savesDir), filepath.Join(d.Data, savesDir)); err != nil {
		return err
	}
	if err := os.Rename(filepath.Join(stage, "data", "library.json"), filepath.Join(d.Data, "library.json")); err != nil {
		return err
	}
	for _, name := range configFiles {
		if err := restoreConfig(filepath.Join(stage, "config", name), filepath.Join(d.Config, name)); err != nil {
			return err
		}
	}
	return nil
}

func swapDir(stage, data, name string) error {
	live, staged, old := filepath.Join(data, name), filepath.Join(stage, "data", name), filepath.Join(stage, "old-"+name)
	if err := os.MkdirAll(staged, 0o755); err != nil {
		return err
	}
	if err := os.Rename(live, old); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	if err := os.Rename(staged, live); err != nil {
		_ = os.Rename(old, live)
		return err
	}
	return nil
}

// mergeDir moves in the files that are not there yet, and leaves the ones that are.
func mergeDir(staged, live string) error {
	return filepath.WalkDir(staged, func(p string, entry fs.DirEntry, err error) error {
		switch {
		case errors.Is(err, fs.ErrNotExist) && p == staged:
			return fs.SkipAll
		case err != nil:
			return err
		case !entry.Type().IsRegular():
			return nil
		}
		rel, err := filepath.Rel(staged, p)
		if err != nil {
			return err
		}
		dest := filepath.Join(live, rel)
		if _, err := os.Lstat(dest); err == nil {
			return nil
		}
		if err := os.MkdirAll(filepath.Dir(dest), 0o700); err != nil {
			return err
		}
		return os.Rename(p, dest)
	})
}

// restoreConfig removes a setting the backup has no file for, so it is back to its default.
func restoreConfig(src, dest string) error {
	data, err := os.ReadFile(src)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		if err := os.Remove(dest); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		return nil
	case err != nil:
		return err
	}
	return atomicfile.WriteFileMkdir(dest, data, 0o600, 0o700)
}
