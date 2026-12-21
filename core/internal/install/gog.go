package install

import (
	"archive/zip"
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"slices"
	"strings"

	"golang.org/x/sys/unix"
)

const (
	gogRoot   = "data/noarch/"
	partMark  = ".dgames-part"
	maxLinked = 4096
)

// inspectGOG recognises the Linux installers of GOG, which are archives with the game ready in a folder. Their own
// setup needs GTK 2 or an old ncurses, and cannot install to a folder with a space in it.
func inspectGOG(file string) (Info, bool) {
	archive, err := zip.OpenReader(file)
	if err != nil {
		return Info{}, false
	}
	defer archive.Close()
	info := Info{Kind: GOG}
	for _, entry := range archive.File {
		rest, inData := strings.CutPrefix(entry.Name, "data/")
		part, _, isDir := strings.Cut(rest, "/")
		// Anything else is for its own setup to choose from.
		if inData && isDir && part != "noarch" && part != "options" {
			return Info{}, false
		}
		if entry.Name == gogRoot+"gameinfo" {
			info.Name = firstLine(entry)
		}
		info.License = info.License || isLicense(entry.Name)
	}
	return info, info.Name != ""
}

func isLicense(name string) bool {
	return strings.HasPrefix(name, gogRoot+"docs/") && strings.Contains(strings.ToLower(path.Base(name)), "license agreement")
}

func firstLine(entry *zip.File) string {
	content, err := entry.Open()
	if err != nil {
		return ""
	}
	defer content.Close()
	line, _ := bufio.NewReader(io.LimitReader(content, 512)).ReadString('\n')
	return strings.TrimSpace(line)
}

// License is the agreement that comes with a GOG game.
func License(file string) ([]byte, error) {
	archive, err := zip.OpenReader(file)
	if err != nil {
		return nil, err
	}
	defer archive.Close()
	i := slices.IndexFunc(archive.File, func(entry *zip.File) bool { return isLicense(entry.Name) })
	if i < 0 {
		return nil, errors.New("there is no license in it")
	}
	content, err := archive.File[i].Open()
	if err != nil {
		return nil, err
	}
	defer content.Close()
	return io.ReadAll(io.LimitReader(content, maxInfo))
}

// CleanPart removes what an unpacking left behind when the app was killed.
func CleanPart(dir string) { _ = os.RemoveAll(dir + partMark) }

// Unpack puts the game in dir, which only appears when all of it worked. progress gets the share that is done.
func Unpack(ctx context.Context, file, dir string, progress func(float64)) error {
	if left, _ := os.ReadDir(dir); len(left) > 0 {
		return errors.New("the install folder already has files in it")
	}
	archive, err := zip.OpenReader(file)
	if err != nil {
		return err
	}
	defer archive.Close()
	var entries []*zip.File
	var total, done uint64
	for _, entry := range archive.File {
		if strings.HasPrefix(entry.Name, gogRoot) && entry.Name != gogRoot {
			entries = append(entries, entry)
			total += entry.UncompressedSize64
		}
	}
	part := dir + partMark
	if err := os.RemoveAll(part); err != nil {
		return err
	}
	if err := os.MkdirAll(part, 0o755); err != nil {
		return err
	}
	defer func() { _ = os.RemoveAll(part) }()
	var disk unix.Statfs_t
	if unix.Statfs(part, &disk) == nil && disk.Bavail*uint64(disk.Bsize) < total {
		return fmt.Errorf("there is not enough space, the game needs %.1f GB", float64(total)/1e9)
	}
	root, err := os.OpenRoot(part)
	if err != nil {
		return err
	}
	defer root.Close()
	count := func(n int) error {
		done += uint64(n)
		progress(float64(done) / float64(max(total, 1)))
		return ctx.Err()
	}
	for _, entry := range entries {
		if err := unpackEntry(root, entry, count); err != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			return fmt.Errorf("cannot unpack: %w", err)
		}
	}
	if err := joinSplit(root); err != nil {
		return fmt.Errorf("cannot join the game's files: %w", err)
	}
	// Only goes when it is empty.
	_ = os.Remove(dir)
	return os.Rename(part, dir)
}

// unpackEntry stays below root, which refuses paths and links that lead out of it.
func unpackEntry(root *os.Root, entry *zip.File, count func(int) error) error {
	name := path.Clean(strings.TrimPrefix(entry.Name, gogRoot))
	if entry.Mode().IsDir() {
		return root.MkdirAll(name, 0o755)
	}
	if err := root.MkdirAll(path.Dir(name), 0o755); err != nil {
		return err
	}
	content, err := entry.Open()
	if err != nil {
		return err
	}
	defer content.Close()
	if entry.Mode()&fs.ModeSymlink != 0 {
		target, err := io.ReadAll(io.LimitReader(content, maxLinked))
		if err != nil {
			return err
		}
		if err := count(len(target)); err != nil {
			return err
		}
		return root.Symlink(string(target), name)
	}
	// Some files are writable for everyone in the archive.
	out, err := root.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, entry.Mode().Perm()&0o755|0o600)
	if err != nil {
		return err
	}
	_, err = io.Copy(out, &counted{content, count})
	return errors.Join(err, out.Close())
}

type counted struct {
	io.Reader
	count func(int) error
}

func (c *counted) Read(p []byte) (int, error) {
	n, err := c.Reader.Read(p)
	if stop := c.count(n); stop != nil {
		return n, stop
	}
	return n, err
}

// joinSplit does what support/postinst.sh is there for: files too large for the archive come in pieces.
func joinSplit(root *os.Root) error {
	list, err := root.ReadFile("support/split_files")
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	for _, name := range strings.Split(string(list), "\n") {
		name = path.Clean(strings.TrimSpace(name))
		if name == "." {
			continue
		}
		pieces, err := piecesOf(root, name)
		if err != nil {
			return err
		}
		if len(pieces) == 0 {
			return fmt.Errorf("%s is missing", name)
		}
		if err := join(root, name, pieces); err != nil {
			return err
		}
	}
	return nil
}

func piecesOf(root *os.Root, name string) ([]string, error) {
	entries, err := fs.ReadDir(root.FS(), path.Dir(name))
	if err != nil {
		return nil, err
	}
	var pieces []string
	for _, entry := range entries {
		if strings.HasPrefix(entry.Name(), path.Base(name)+".split") {
			pieces = append(pieces, path.Join(path.Dir(name), entry.Name()))
		}
	}
	slices.Sort(pieces)
	return pieces, nil
}

func join(root *os.Root, name string, pieces []string) (err error) {
	out, err := root.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o644)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, out.Close()) }()
	for _, piece := range pieces {
		in, err := root.Open(piece)
		if err != nil {
			return err
		}
		info, err := in.Stat()
		if err == nil {
			_, err = io.Copy(out, in)
		}
		_ = in.Close()
		if err != nil {
			return err
		}
		_ = root.Chmod(name, info.Mode().Perm())
		if err := root.Remove(piece); err != nil {
			return err
		}
	}
	return nil
}
