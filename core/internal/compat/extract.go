package compat

import (
	"archive/tar"
	"compress/gzip"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path"
	"path/filepath"
)

// Formats of archives, which their addresses end in.
const (
	plainTar = ".tar"
	gzipTar  = ".tar.gz"
	xzTar    = ".tar.xz"
)

// extract unpacks into dir and nowhere else: os.Root refuses paths and links that lead out of it.
func extract(ctx context.Context, archive io.Reader, format, dir string) error {
	switch format {
	case gzipTar:
		unzipped, err := gzip.NewReader(archive)
		if err != nil {
			return err
		}
		defer unzipped.Close()
		archive = unzipped
	case xzTar:
		return unxz(ctx, archive, dir)
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return err
	}
	defer root.Close()
	entries := tar.NewReader(archive)
	for {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		header, err := entries.Next()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err == nil {
			err = unpack(root, header, entries)
		}
		if err != nil {
			return fmt.Errorf("cannot unpack: %w", err)
		}
	}
}

// unxz leaves xz to the system's own tool, which is much faster than one in Go and is there on every distribution.
func unxz(ctx context.Context, archive io.Reader, dir string) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	xz := exec.CommandContext(ctx, "xz", "--decompress", "--stdout", "--threads=0")
	xz.Stdin = archive
	out, err := xz.StdoutPipe()
	if err != nil {
		return err
	}
	if err := xz.Start(); err != nil {
		return fmt.Errorf("cannot unpack, install xz: %w", err)
	}
	err = extract(ctx, out, plainTar, dir)
	if err != nil {
		cancel()
	}
	// What follows the end of the archive, so that xz is not left writing.
	_, _ = io.Copy(io.Discard, out)
	return errors.Join(err, xz.Wait())
}

func unpack(root *os.Root, header *tar.Header, content io.Reader) error {
	name := path.Clean(header.Name)
	if name == "." {
		return nil
	}
	mode := header.FileInfo().Mode().Perm()
	if header.Typeflag == tar.TypeDir {
		// Without write access for the owner, nothing could be put in it.
		return root.MkdirAll(name, mode|0o700)
	}
	if err := root.MkdirAll(path.Dir(name), 0o755); err != nil {
		return err
	}
	switch header.Typeflag {
	case tar.TypeReg:
		file, err := root.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, mode|0o200)
		if err != nil {
			return err
		}
		_, err = io.Copy(file, content)
		if closeErr := file.Close(); err == nil {
			err = closeErr
		}
		if err != nil {
			return err
		}
		return root.Chtimes(name, header.ModTime, header.ModTime)
	case tar.TypeSymlink:
		return root.Symlink(header.Linkname, name)
	case tar.TypeLink:
		return root.Link(path.Clean(header.Linkname), name)
	}
	return nil
}

func folderSize(dir string) int64 {
	var total int64
	_ = filepath.WalkDir(dir, func(_ string, entry fs.DirEntry, err error) error {
		if err != nil || !entry.Type().IsRegular() {
			return nil
		}
		if info, err := entry.Info(); err == nil {
			total += info.Size()
		}
		return nil
	})
	return total
}
