package backend

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/allanabiud/dux-games/core/internal/compat"
	"github.com/allanabiud/dux-games/core/internal/library"
	"github.com/duxlabs-dev/dux-go/ipc"
	"github.com/duxlabs-dev/dux-go/ipc/params"
)

const (
	phasePrefix   = "prefix"
	phaseDownload = "download"
	phaseInstall  = "install"
	phaseEnded    = "ended"

	lookInterval = 500 * time.Millisecond
	outputTail   = 8 << 10
	shownLines   = 6
)

var (
	errAdding = errors.New("components are still being added to another game")
	// curlMeter is a line like "  45  24.3M   45  11.1M    0     0  1200k      0  0:00:20 ...".
	curlMeter = regexp.MustCompile(`^\s*(\d{1,3})\s+[\d.]+[kMGT]?\s+\d{1,3}\s+[\d.]+[kMGT]?\s+\d{1,3}\s`)
	curlTitle = regexp.MustCompile(`^\s*(% Total|Dload)\b`)
)

// addition is what winetricks is adding, or added last. It works through the names in their order.
type addition struct {
	Game    string   `json:"game"`
	Names   []string `json:"names"`
	Done    []string `json:"done"`
	Phase   string   `json:"phase"`
	Percent int      `json:"percent"`
	// Since is when the current component was started, in unix seconds.
	Since   int64 `json:"since"`
	Stopped bool  `json:"stopped"`
	// Output has the last lines when something was not added.
	Output []string `json:"output"`

	prefix   string
	output   string
	ownFile  bool
	logStart int64
	isNew    bool
}

type adding struct {
	mu      sync.Mutex
	current *addition
}

func (a *addition) active() bool { return a != nil && a.Phase != phaseEnded }

func (a *addition) logFile() string { return filepath.Join(a.prefix, "winetricks.log") }

// look reads how far winetricks is, and tells whether that changed.
func (a *addition) look() bool {
	before := *a
	a.Done = a.finished()
	if len(a.Done) != len(before.Done) {
		a.Since = time.Now().Unix()
	}
	a.Phase, a.Percent = readPhase(readEnd(a.output, outputTail))
	if a.isNew && a.Phase == phaseInstall && len(a.Done) == 0 && !compat.IsPrefix(a.prefix) {
		a.Phase = phasePrefix
	}
	return a.Phase != before.Phase || a.Percent != before.Percent || len(a.Done) != len(before.Done)
}

// finished has what winetricks wrote down since it was started.
func (a *addition) finished() []string {
	done := []string{}
	file, err := os.Open(a.logFile())
	if err != nil {
		return done
	}
	defer file.Close()
	if _, err := file.Seek(a.logStart, io.SeekStart); err != nil {
		return done
	}
	data, _ := io.ReadAll(file)
	written := strings.Fields(string(data))
	for _, name := range a.Names {
		if slices.Contains(written, name) {
			done = append(done, name)
		}
	}
	return done
}

// readPhase goes by the last line, as curl keeps writing its meter while it downloads.
func readPhase(output string) (string, int) {
	lines := splitOutput(output)
	if len(lines) == 0 {
		return phaseInstall, 0
	}
	last := lines[len(lines)-1]
	if curlTitle.MatchString(last) {
		return phaseDownload, 0
	}
	meter := curlMeter.FindStringSubmatch(last)
	if meter == nil {
		return phaseInstall, 0
	}
	percent, _ := strconv.Atoi(meter[1])
	if percent >= 100 {
		return phaseInstall, 0
	}
	return phaseDownload, percent
}

func splitOutput(output string) []string {
	return strings.FieldsFunc(output, func(r rune) bool { return r == '\n' || r == '\r' })
}

// lastLines leaves out download meters and separators.
func lastLines(output string) []string {
	lines := slices.DeleteFunc(splitOutput(output), func(line string) bool {
		return strings.Trim(line, "- \t") == "" || curlTitle.MatchString(line) || curlMeter.MatchString(line)
	})
	return lines[max(0, len(lines)-shownLines):]
}

func readEnd(path string, limit int64) string {
	file, err := os.Open(path)
	if err != nil {
		return ""
	}
	defer file.Close()
	if info, err := file.Stat(); err == nil && info.Size() > limit {
		_, _ = file.Seek(-limit, io.SeekEnd)
	}
	data, _ := io.ReadAll(io.LimitReader(file, limit))
	return string(data)
}

func (b *Backend) publishAddition() {
	b.adding.mu.Lock()
	defer b.adding.mu.Unlock()
	state := map[string]any{}
	if b.adding.current != nil {
		state["addition"] = *b.adding.current
	}
	b.bus.Publish(topicComponents, state)
}

func (b *Backend) handleComponents(_ context.Context, w *ipc.ConnWriter, req ipc.Request, _ *ipc.Subscriber) {
	game, err := b.library.Get(params.StringOpt(req.Params, "id", ""))
	if err != nil {
		respond(w, req, nil, err)
		return
	}
	list, err := b.compat.Components(game)
	respond(w, req, map[string]any{"components": list}, err)
}

func (b *Backend) handleAddComponents(_ context.Context, w *ipc.ConnWriter, req ipc.Request, _ *ipc.Subscriber) {
	game, err := b.library.Get(params.StringOpt(req.Params, "id", ""))
	if err != nil {
		respond(w, req, nil, err)
		return
	}
	respond(w, req, nil, b.addComponents(game, params.StringSlice(req.Params, "names")))
}

func (b *Backend) addComponents(game library.Game, names []string) error {
	b.adding.mu.Lock()
	defer b.adding.mu.Unlock()
	if b.adding.current.active() {
		return errAdding
	}
	next := &addition{Game: game.ID, Done: []string{}, Output: []string{}, Phase: phaseInstall, Since: time.Now().Unix(), prefix: game.Prefix}
	if info, err := os.Stat(next.logFile()); err == nil {
		next.logStart = info.Size()
	}
	spare := filepath.Join(b.stateDir, "components.log")
	_, output, err := b.runTool(game, spare, func(through *compat.Launch) (err error) {
		next.isNew = through.New
		next.Names, err = b.compat.AddComponents(game, through, names)
		return err
	})
	if err != nil {
		return err
	}
	next.output, next.ownFile = output, output == spare
	b.adding.current = next
	go b.followAddition(next)
	return nil
}

func (b *Backend) followAddition(a *addition) {
	b.publishAddition()
	ticker := time.NewTicker(lookInterval)
	defer ticker.Stop()
	for {
		select {
		case <-b.ctx.Done():
			return
		case <-ticker.C:
		}
		_, running := b.runner.Running()[toolKey(a.Game)]
		b.adding.mu.Lock()
		changed := a.look()
		if !running {
			a.end()
		}
		b.adding.mu.Unlock()
		if changed || !running {
			b.publishAddition()
		}
		if !running {
			return
		}
	}
}

func (a *addition) end() {
	a.Phase, a.Percent = phaseEnded, 0
	if len(a.Done) < len(a.Names) && !a.Stopped {
		a.Output = lastLines(readEnd(a.output, outputTail))
	}
	if a.ownFile {
		_ = os.Remove(a.output)
	}
}

// additionStopped tells a stop by the user from a failure.
func (b *Backend) additionStopped(key string) {
	b.adding.mu.Lock()
	defer b.adding.mu.Unlock()
	if a := b.adding.current; a.active() && toolKey(a.Game) == key {
		a.Stopped = true
	}
}
