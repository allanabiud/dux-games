package saves

import (
	"archive/zip"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

const (
	metaName = "saves.json"
	// More than this is no save, but most likely a whole folder of the game that a path names.
	largest   = 1 << 30
	stampForm = "20060102-150405"
)

var (
	ErrNoSaves   = errors.New("no saves were found")
	ErrTooLarge  = errors.New("the saves are larger than 1 GB, which is more than saves should be")
	ErrNoBackup  = errors.New("there is no such backup")
	ErrNoPlace   = errors.New("the place the saves go is missing: start the game once first")
	errNotBackup = errors.New("the file is not a backup of saves")
)

// Why a backup was made. Only the automatic ones make way for newer ones; the others stay until deleted.
const (
	KindPlay    = "play"
	KindAuto    = "auto"
	KindYou     = "you"
	KindRestore = "restore"
	KindPrefix  = "prefix"
)

// rotates tells whether a backup of this kind gives way to newer ones. Those made before kinds existed do.
func rotates(kind string) bool { return kind == "" || kind == KindPlay || kind == KindAuto }

// Backup is one backup of a game's saves.
type Backup struct {
	File    string    `json:"file"`
	Created time.Time `json:"created"`
	Files   int       `json:"files"`
	Bytes   int64     `json:"bytes"`
	Kind    string    `json:"kind,omitempty"`
}

type meta struct {
	Game    string    `json:"game"`
	Name    string    `json:"name"`
	Entry   string    `json:"entry"`
	Created time.Time `json:"created"`
	Kind    string    `json:"kind,omitempty"`
	Files   []File    `json:"files"`
	// Digest tells whether the saves changed since the last backup.
	Digest string `json:"digest"`
}

// Store keeps the backups of saves, a folder for each game.
type Store struct {
	Dir string
}

func (s Store) gameDir(id string) string {
	return filepath.Join(s.Dir, id)
}

// known refuses an id that is no folder of its own in the store, so a request can't reach outside it.
func known(id string) error {
	if id == "" || id == "." || id == ".." || strings.ContainsAny(id, `/\`) {
		return ErrNoBackup
	}
	return nil
}

// Save backs the files up, unless they are the same as in the last backup. It keeps the newest ones and reports the
// backup made, or false when nothing changed.
func (s Store) Save(id, name, entry, kind string, files []File, keep int, now time.Time) (Backup, bool, error) {
	if err := known(id); err != nil {
		return Backup{}, false, err
	}
	if len(files) == 0 {
		return Backup{}, false, ErrNoSaves
	}
	var total int64
	for _, file := range files {
		total += file.Size
	}
	if total > largest {
		return Backup{}, false, ErrTooLarge
	}
	dir := s.gameDir(id)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return Backup{}, false, err
	}
	tmp, err := os.CreateTemp(dir, ".saving-*")
	if err != nil {
		return Backup{}, false, err
	}
	defer func() { _ = os.Remove(tmp.Name()) }()
	m := meta{Game: id, Name: name, Entry: entry, Kind: kind, Created: now.UTC()}
	if err := write(tmp, &m, files); err != nil {
		_ = tmp.Close()
		return Backup{}, false, err
	}
	if err := tmp.Close(); err != nil {
		return Backup{}, false, err
	}
	backups, err := s.List(id)
	if err != nil {
		return Backup{}, false, err
	}
	if len(backups) > 0 {
		if last, err := s.read(id, backups[0].File); err == nil && last.Digest == m.Digest {
			return backups[0], false, nil
		}
	}
	file := freeName(dir, m.Created)
	if err := os.Rename(tmp.Name(), filepath.Join(dir, file)); err != nil {
		return Backup{}, false, err
	}
	made := summary(file, m)
	return made, true, s.prune(id, keep)
}

// freeName names a backup by when it was made, and never the same as one there, which it would replace.
func freeName(dir string, at time.Time) string {
	stamp := at.Format(stampForm)
	name := stamp + ".zip"
	for n := 2; exists(filepath.Join(dir, name)); n++ {
		name = fmt.Sprintf("%s-%d.zip", stamp, n)
	}
	return name
}

// write zips the files and fills in what they were, with a digest of their contents.
func write(out io.Writer, m *meta, files []File) error {
	zw := zip.NewWriter(out)
	digest := sha256.New()
	for _, file := range files {
		src, err := os.Open(file.Path)
		if err != nil {
			continue
		}
		w, err := zw.Create("files/" + zipName(file.Logical))
		if err == nil {
			_, _ = fmt.Fprintf(digest, "%s\x00", file.Logical)
			file.Size, err = io.Copy(io.MultiWriter(w, digest), src)
		}
		_ = src.Close()
		if err != nil {
			return err
		}
		m.Files = append(m.Files, file)
	}
	if len(m.Files) == 0 {
		return ErrNoSaves
	}
	m.Digest = hex.EncodeToString(digest.Sum(nil))
	data, err := json.Marshal(m)
	if err != nil {
		return err
	}
	w, err := zw.Create(metaName)
	if err == nil {
		_, err = w.Write(data)
	}
	if err != nil {
		return err
	}
	return zw.Close()
}

// zipName keeps the placeholder's name as the first folder: <winAppData>/Game becomes winAppData/Game.
func zipName(logical string) string {
	return strings.NewReplacer("<", "", ">", "").Replace(logical)
}

func summary(file string, m meta) Backup {
	b := Backup{File: file, Created: m.Created, Files: len(m.Files), Kind: m.Kind}
	for _, f := range m.Files {
		b.Bytes += f.Size
	}
	return b
}

// Delete removes one of a game's backups.
func (s Store) Delete(id, file string) error {
	name := filepath.Base(file)
	if known(id) != nil || !strings.HasSuffix(name, ".zip") || strings.HasPrefix(name, ".") {
		return ErrNoBackup
	}
	err := os.Remove(filepath.Join(s.gameDir(id), name))
	if errors.Is(err, os.ErrNotExist) {
		return ErrNoBackup
	}
	return err
}

// List gives a game's backups, the newest first.
func (s Store) List(id string) ([]Backup, error) {
	if err := known(id); err != nil {
		return nil, err
	}
	entries, err := os.ReadDir(s.gameDir(id))
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var backups []Backup
	for _, entry := range entries {
		if !strings.HasSuffix(entry.Name(), ".zip") || strings.HasPrefix(entry.Name(), ".") {
			continue
		}
		m, err := s.read(id, entry.Name())
		if err != nil {
			continue
		}
		backups = append(backups, summary(entry.Name(), m))
	}
	slices.SortFunc(backups, func(a, b Backup) int { return b.Created.Compare(a.Created) })
	return backups, nil
}

func (s Store) read(id, file string) (meta, error) {
	zr, err := zip.OpenReader(filepath.Join(s.gameDir(id), filepath.Base(file)))
	if err != nil {
		return meta{}, err
	}
	defer zr.Close()
	return readMeta(&zr.Reader)
}

func readMeta(zr *zip.Reader) (meta, error) {
	f, err := zr.Open(metaName)
	if err != nil {
		return meta{}, errNotBackup
	}
	defer f.Close()
	var m meta
	if err := json.NewDecoder(io.LimitReader(f, 16<<20)).Decode(&m); err != nil {
		return meta{}, errNotBackup
	}
	return m, nil
}

func (s Store) prune(id string, keep int) error {
	backups, err := s.List(id)
	if err != nil {
		return err
	}
	backups = slices.DeleteFunc(backups, func(b Backup) bool { return !rotates(b.Kind) })
	if len(backups) <= max(1, keep) {
		return nil
	}
	for _, old := range backups[max(1, keep):] {
		if err := os.Remove(filepath.Join(s.gameDir(id), old.File)); err != nil {
			return err
		}
	}
	return nil
}

// Restore puts a backup's files back where the placeholders stand now, which may be a new prefix. Files that are
// there and not in the backup stay.
func (s Store) Restore(id, file string, places map[string]string) (int, error) {
	if err := known(id); err != nil {
		return 0, err
	}
	name := filepath.Base(file)
	zr, err := zip.OpenReader(filepath.Join(s.gameDir(id), name))
	if errors.Is(err, os.ErrNotExist) {
		return 0, ErrNoBackup
	}
	if err != nil {
		return 0, err
	}
	defer zr.Close()
	m, err := readMeta(&zr.Reader)
	if err != nil {
		return 0, err
	}
	targets := make(map[string]string, len(m.Files))
	for _, f := range m.Files {
		dest, err := destination(f.Logical, places)
		if err != nil {
			return 0, err
		}
		targets["files/"+zipName(f.Logical)] = dest
	}
	restored := 0
	for _, f := range zr.File {
		dest, ok := targets[f.Name]
		if !ok {
			continue
		}
		if err := unpack(f, dest); err != nil {
			return restored, err
		}
		restored++
	}
	return restored, nil
}

// destination is where a file goes now, never outside the folder its placeholder stands for.
func destination(logical string, places map[string]string) (string, error) {
	start, ok := leading(logical)
	root := places[start]
	if !ok || root == "" {
		return "", ErrNoPlace
	}
	rel := path.Clean(strings.TrimPrefix(strings.TrimPrefix(logical, start), "/"))
	if !filepath.IsLocal(rel) {
		return "", errNotBackup
	}
	return filepath.Join(root, filepath.FromSlash(rel)), nil
}

func unpack(f *zip.File, dest string) error {
	if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
		return err
	}
	r, err := f.Open()
	if err != nil {
		return err
	}
	defer r.Close()
	tmp, err := os.CreateTemp(filepath.Dir(dest), ".restoring-*")
	if err != nil {
		return err
	}
	defer func() { _ = os.Remove(tmp.Name()) }()
	n, err := io.Copy(tmp, io.LimitReader(r, largest+1))
	if cerr := tmp.Close(); err == nil {
		err = cerr
	}
	switch {
	case err != nil:
		return err
	case n > largest:
		return ErrTooLarge
	}
	if info, err := os.Stat(dest); err == nil {
		_ = os.Chmod(tmp.Name(), info.Mode().Perm())
	} else {
		_ = os.Chmod(tmp.Name(), 0o644)
	}
	return os.Rename(tmp.Name(), dest)
}
