package compat

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"time"
)

const (
	downloadTries = 5
	stallLimit    = 45 * time.Second
)

var (
	errChecksum = errors.New("the download is damaged, try again")
	errRefused  = errors.New("the download server refused")
)

// download leaves the checked file at path. What an interrupted one got stays there to go on from.
func download(ctx context.Context, client *http.Client, address, sum, path string, size int64, progress func(done int64)) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	file, err := os.OpenFile(path, os.O_RDWR|os.O_CREATE, 0o600)
	if err != nil {
		return err
	}
	defer file.Close()
	for try := 1; ; try++ {
		before, _ := file.Seek(0, io.SeekEnd)
		err := resume(ctx, client, address, file, size, progress)
		if err == nil {
			break
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if errors.Is(err, errRefused) {
			return err
		}
		if after, _ := file.Seek(0, io.SeekEnd); after > before {
			try = 1
		}
		if try >= downloadTries {
			return err
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(retryPause * time.Duration(try)):
		}
	}
	if _, err := file.Seek(0, io.SeekStart); err != nil {
		return err
	}
	hash := sha256.New()
	if _, err := io.Copy(hash, file); err != nil {
		return err
	}
	if hex.EncodeToString(hash.Sum(nil)) != sum {
		_ = os.Remove(path)
		return errChecksum
	}
	return nil
}

var retryPause = 2 * time.Second

func resume(ctx context.Context, client *http.Client, address string, file *os.File, size int64, progress func(int64)) error {
	done, err := file.Seek(0, io.SeekEnd)
	if err != nil {
		return err
	}
	if done == size {
		progress(done)
		return nil
	}
	if done > size {
		done = 0
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	stalled := time.AfterFunc(stallLimit, cancel)
	defer stalled.Stop()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return err
	}
	if done > 0 {
		req.Header.Set("Range", fmt.Sprintf("bytes=%d-", done))
	}
	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("the download stopped: %w", err)
	}
	defer resp.Body.Close()
	switch resp.StatusCode {
	case http.StatusPartialContent:
	case http.StatusOK:
		done = 0
	case http.StatusNotFound, http.StatusForbidden, http.StatusGone, http.StatusRequestedRangeNotSatisfiable:
		return fmt.Errorf("%w: %s", errRefused, resp.Status)
	default:
		return fmt.Errorf("the download server answered %s", resp.Status)
	}
	if err := file.Truncate(done); err != nil {
		return err
	}
	if _, err := file.Seek(done, io.SeekStart); err != nil {
		return err
	}
	// One byte more than expected is enough to notice that it is not the right file.
	body := io.LimitReader(resp.Body, size-done+1)
	buffer := make([]byte, 256<<10)
	for {
		n, readErr := body.Read(buffer)
		if n > 0 {
			stalled.Reset(stallLimit)
			if _, err := file.Write(buffer[:n]); err != nil {
				return err
			}
			done += int64(n)
			progress(done)
		}
		switch {
		case readErr == io.EOF && done == size:
			return nil
		case readErr == io.EOF:
			return errors.New("the download ended early")
		case readErr != nil:
			return fmt.Errorf("the download stopped: %w", readErr)
		}
	}
}
