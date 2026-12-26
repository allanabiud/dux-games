package backend

import (
	"context"
	"errors"
	"io"
	"os"

	"github.com/duxlabs-dev/dux-go/ipc"
	"github.com/duxlabs-dev/dux-go/ipc/params"
)

// logChunk is the most of a log sent at once. A new reader gets the end of it.
const logChunk = 256 << 10

var errNoLog = errors.New("there is no log of this game yet")

// handleLog sends what was added to the game's latest log since offset, so a window can follow it while the game runs.
// It starts over when another run began.
func (b *Backend) handleLog(_ context.Context, w *ipc.ConnWriter, req ipc.Request, _ *ipc.Subscriber) {
	id := params.StringOpt(req.Params, "id", "")
	path := b.runner.LatestLog(id)
	if path == "" {
		respond(w, req, nil, errNoLog)
		return
	}
	text, start, end, err := readLog(path, params.StringOpt(req.Params, "file", ""), int64(params.IntOpt(req.Params, "offset", -1)))
	respond(w, req, map[string]any{
		"file":    path,
		"text":    text,
		"offset":  end,
		"restart": start >= 0,
		"cut":     start > 0,
		"running": b.runner.PID(id) > 0,
	}, err)
}

// readLog reads from offset in path, or from near the end when the window had another file. start is where a new read
// began, or -1 when it went on from offset.
func readLog(path, known string, offset int64) (text string, start, end int64, err error) {
	f, err := os.Open(path)
	if err != nil {
		return "", 0, 0, err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return "", 0, 0, err
	}
	size := info.Size()
	from, start := offset, int64(-1)
	if known != path || offset < 0 || offset > size {
		from = max(0, size-logChunk)
		start = from
	}
	data, err := io.ReadAll(io.NewSectionReader(f, from, min(size-from, logChunk)))
	if err != nil {
		return "", 0, 0, err
	}
	return string(data), start, from + int64(len(data)), nil
}
