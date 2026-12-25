package backend

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/allanabiud/dux-games/core/internal/compat"
	"github.com/allanabiud/dux-games/core/internal/install"
	"github.com/allanabiud/dux-games/core/internal/library"
	"github.com/allanabiud/dux-games/core/internal/runner"
	"github.com/duxlabs-dev/dux-go/atomicfile"
	"github.com/duxlabs-dev/dux-go/ipc"
	"github.com/duxlabs-dev/dux-go/ipc/params"
	"github.com/duxlabs-dev/dux-go/log"
)

const (
	// stageUnpack is done by the app itself, for a GOG game. stagePrefix fills the new prefix, stageRun is the installer itself, and stageDone waits for the user.
	stageUnpack = "unpack"
	stagePrefix = "prefix"
	stageRun    = "run"
	stageDone   = "done"

	progressInterval = 250 * time.Millisecond
)

var (
	errToolRunning = errors.New("a Windows tool of this game is still open")
	errGameRunning = errors.New("close the game first")
	errNoInstall   = errors.New("there is no installation")
)

func toolKey(id string) string { return "tool-" + id }

// installation is a game on its way into the library. The ID is the one it will get there.
type installation struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Installer string `json:"installer"`
	Kind      string `json:"kind"`
	Platform  string `json:"platform"`
	Dir       string `json:"dir"`
	Prefix    string `json:"prefix"`
	Runner    string `json:"runner"`
	Stage     string `json:"stage"`
	Stopping  bool   `json:"stopping,omitempty"`
	Error     string `json:"error,omitempty"`
	// Progress is the share that is unpacked.
	Progress float64 `json:"progress,omitempty"`
	// Before are the programs that were in the folder already, or the menu entries for a Linux game.
	Before  []string         `json:"before,omitempty"`
	Choices []install.Choice `json:"choices,omitempty"`
}

func (i *installation) game() library.Game {
	return library.Game{ID: i.ID, Name: i.Name, Platform: i.Platform, Runner: i.Runner, Prefix: i.Prefix, Dir: filepath.Dir(i.Installer)}
}

// setup holds the one installation there can be, also while the app is closed.
type setup struct {
	file string
	// license is where a license goes to be read.
	license string

	mu      sync.Mutex
	current *installation
	cancel  context.CancelFunc
}

func newSetup(file, license string) *setup {
	s := &setup{file: file, license: license}
	data, err := os.ReadFile(file)
	if err != nil {
		return s
	}
	var stored installation
	if err := json.Unmarshal(data, &stored); err != nil || stored.ID == "" {
		log.Warnf("cannot read the installation: %v", err)
		return s
	}
	s.current = &stored
	return s
}

func (s *setup) get() *installation {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.current == nil {
		return nil
	}
	copied := *s.current
	return &copied
}

func (s *setup) set(next *installation) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.current = next
	if next == nil {
		_ = os.Remove(s.file)
		return
	}
	data, err := json.Marshal(next)
	if err == nil {
		err = atomicfile.WriteFileMkdir(s.file, data, 0o600, 0o700)
	}
	if err != nil {
		log.Warnf("cannot save the installation: %v", err)
	}
}

// claim is false when there is an installation already.
func (s *setup) claim(next *installation) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.current != nil {
		return false
	}
	copied := *next
	s.current = &copied
	return true
}

func (s *setup) busy() bool {
	current := s.get()
	return current != nil && current.Stage != stageDone
}

func (s *setup) uses(runnerID string, runnerOf func(library.Game) string) bool {
	current := s.get()
	return current != nil && current.Platform == library.Windows && current.Stage != stageDone && runnerOf(library.Game{Runner: current.Runner}) == runnerID
}

func (b *Backend) publishSetup() {
	b.publishing.Lock()
	defer b.publishing.Unlock()
	state := map[string]any{}
	if current := b.setup.get(); current != nil {
		current.Before = nil
		state["install"] = current
	}
	b.bus.Publish(topicInstall, state)
}

func (b *Backend) handleInspect(_ context.Context, w *ipc.ConnWriter, req ipc.Request, _ *ipc.Subscriber) {
	info, err := install.Inspect(params.StringOpt(req.Params, "path", ""))
	respond(w, req, map[string]any{"name": info.Name, "kind": info.Kind, "platform": info.Platform, "license": info.License}, err)
}

func (b *Backend) handleInstall(_ context.Context, w *ipc.ConnWriter, req ipc.Request, _ *ipc.Subscriber) {
	next := &installation{
		Name:      strings.TrimSpace(params.StringOpt(req.Params, "name", "")),
		Installer: params.StringOpt(req.Params, "path", ""),
		Dir:       params.StringOpt(req.Params, "dir", ""),
		Runner:    params.StringOpt(req.Params, "runner", ""),
	}
	if params.BoolOpt(req.Params, "makeExecutable", false) {
		if err := makeExecutable(next.Installer); err != nil {
			respond(w, req, nil, err)
			return
		}
	}
	err := b.install(next)
	if errors.Is(err, install.ErrNotExecutable) {
		respond(w, req, map[string]any{"needsExecutable": true}, nil)
		return
	}
	respond(w, req, nil, err)
}

// handleLicense puts the license where the desktop can open it.
func (b *Backend) handleLicense(_ context.Context, w *ipc.ConnWriter, req ipc.Request, _ *ipc.Subscriber) {
	text, err := install.License(params.StringOpt(req.Params, "path", ""))
	if err == nil {
		err = atomicfile.WriteFileMkdir(b.setup.license, text, 0o600, 0o700)
	}
	respond(w, req, map[string]any{"path": b.setup.license}, err)
}

func (b *Backend) install(next *installation) error {
	switch {
	case next.Name == "":
		return errors.New("a game needs a name")
	case !filepath.IsAbs(next.Installer):
		return errors.New("the installer has to be a full path")
	case !filepath.IsAbs(next.Dir):
		return errors.New("the install folder has to be a full path")
	}
	next.Dir = filepath.Clean(next.Dir)
	info, err := install.Inspect(next.Installer)
	if err != nil {
		return err
	}
	next.Kind, next.Platform = info.Kind, info.Platform
	next.ID, next.Prefix = b.library.NewPrefix(next.Name)
	next.Before = install.Programs(next.Dir)
	next.Stage = stageRun
	if next.Platform != library.Windows {
		next.Prefix, next.Runner = "", ""
		next.Before = install.MenuEntries()
	}
	if !b.setup.claim(next) {
		return errors.New("finish the other installation first")
	}
	if err := b.startSetup(next); err != nil {
		b.setup.set(nil)
		if next.Prefix != "" {
			// Only goes when nothing is in it.
			_ = os.Remove(next.Prefix)
		}
		return err
	}
	return nil
}

// startSetup runs the installer. Wine fills the prefix on its own first, to unlink it from the user's desktop before
// the installer puts its shortcuts there. Proton never links it.
func (b *Backend) startSetup(current *installation) error {
	if current.Kind == install.GOG {
		b.unpack(current)
		return nil
	}
	program, err := install.Command(current.Installer, current.Kind, current.Dir)
	if err != nil {
		return err
	}
	game := current.game()
	current.Stage = stageRun
	if current.Platform == library.Windows {
		through, err := b.compat.Prepare(b.ctx, game)
		if err != nil {
			return err
		}
		game.Env = through.Env
		if through.New && compat.IsWine(through.Runner) {
			program = []string{"wineboot", "-i"}
			current.Stage = stagePrefix
		}
		program = append(slices.Clone(through.Command), program...)
	}
	b.setup.set(current)
	if err := b.runner.Run(current.ID, game, program); err != nil {
		return err
	}
	go b.keepAwake()
	go b.updateTray()
	b.publishSetup()
	return nil
}

func (b *Backend) unpack(current *installation) {
	ctx, cancel := context.WithCancel(b.ctx)
	current.Stage = stageUnpack
	b.setup.set(current)
	b.setup.mu.Lock()
	b.setup.cancel = cancel
	b.setup.mu.Unlock()
	b.publishSetup()
	go func() {
		defer cancel()
		var shown time.Time
		err := install.Unpack(ctx, current.Installer, current.Dir, func(done float64) {
			if time.Since(shown) < progressInterval {
				return
			}
			shown = time.Now()
			b.setup.progress(done)
			b.publishSetup()
		})
		if ctx.Err() != nil {
			b.setup.set(nil)
			b.publishSetup()
			b.idle("")
			return
		}
		finished := *current
		b.finishSetup(&finished, err)
	}()
}

func (s *setup) progress(done float64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.current != nil {
		s.current.Progress = done
	}
}

// setupEnded runs whenever anything the runner followed is over.
func (b *Backend) setupEnded(id string) {
	current := b.setup.get()
	if current == nil || current.ID != id || current.Stage == stageDone {
		return
	}
	if current.Stage == stagePrefix && !current.Stopping {
		if !compat.IsPrefix(current.Prefix) {
			b.finishSetup(current, errors.New("the prefix could not be made"))
			return
		}
		detachDesktop(current.Prefix)
		if err := b.startSetup(current); err != nil {
			b.finishSetup(current, err)
		}
		return
	}
	b.finishSetup(current, nil)
}

func (b *Backend) finishSetup(current *installation, failure error) {
	switch {
	case current.Platform == library.Windows:
		current.Choices = install.Find(current.Name, current.Prefix, current.Dir, current.Before)
	case failure == nil:
		current.Choices = install.FindLinux(current.Dir, current.Before)
	}
	current.Stage, current.Stopping = stageDone, false
	if failure != nil {
		current.Error = failure.Error()
	}
	b.setup.set(current)
	b.publishSetup()
	b.mu.Lock()
	hidden := b.window.hidden
	b.mu.Unlock()
	if hidden {
		b.showWindow("")
	}
}

// resumeSetup catches an installer that ended while the app was gone.
func (b *Backend) resumeSetup() {
	current := b.setup.get()
	if current == nil || current.Stage == stageDone {
		return
	}
	if current.Stage == stageUnpack {
		install.CleanPart(current.Dir)
		b.setup.set(nil)
		return
	}
	if _, running := b.runner.Running()[current.ID]; !running {
		b.finishSetup(current, nil)
	}
}

// detachDesktop gives the prefix a desktop of its own, where shortcuts bother nobody.
func detachDesktop(prefix string) {
	desktops, _ := filepath.Glob(filepath.Join(prefix, "drive_c/users/*/Desktop"))
	for _, path := range desktops {
		if info, err := os.Lstat(path); err != nil || info.Mode()&os.ModeSymlink == 0 {
			continue
		}
		if err := os.Remove(path); err == nil {
			_ = os.Mkdir(path, 0o755)
		}
	}
}

func (b *Backend) handleInstallStop(_ context.Context, w *ipc.ConnWriter, req ipc.Request, _ *ipc.Subscriber) {
	b.setup.mu.Lock()
	current := b.setup.current
	if current == nil || current.Stage == stageDone {
		b.setup.mu.Unlock()
		respond(w, req, nil, errNoInstall)
		return
	}
	// The second time it is not asked anymore.
	id, force := current.ID, current.Stopping
	current.Stopping = true
	if current.Stage == stageUnpack {
		b.setup.cancel()
		b.setup.mu.Unlock()
		respond(w, req, nil, nil)
		return
	}
	b.setup.mu.Unlock()
	err := b.runner.Stop(id, force)
	b.publishSetup()
	respond(w, req, nil, err)
}

// handleInstallDiscard deletes the prefix, if there is one. What is outside of it is the user's to delete.
func (b *Backend) handleInstallDiscard(_ context.Context, w *ipc.ConnWriter, req ipc.Request, _ *ipc.Subscriber) {
	current := b.setup.get()
	if current == nil || current.Stage != stageDone {
		respond(w, req, nil, errNoInstall)
		return
	}
	if used := slices.ContainsFunc(b.library.List(), func(g library.Game) bool { return g.Prefix == current.Prefix }); !used && current.Prefix != "" {
		if err := os.RemoveAll(current.Prefix); err != nil {
			respond(w, req, nil, err)
			return
		}
	}
	b.setup.set(nil)
	b.publishSetup()
	respond(w, req, nil, nil)
}

// saveInstalled gives the game the ID its prefix was named after, which makes the prefix its own.
func (b *Backend) saveInstalled(game library.Game) (library.Game, error) {
	current := b.setup.get()
	if current == nil || current.Stage != stageDone {
		return library.Game{}, errNoInstall
	}
	saved, err := b.library.Add(current.ID, game)
	if err != nil {
		return library.Game{}, err
	}
	b.setup.set(nil)
	b.publishSetup()
	return saved, nil
}

// handleTool runs something else in the prefix of a game.
func (b *Backend) handleTool(_ context.Context, w *ipc.ConnWriter, req ipc.Request, _ *ipc.Subscriber) {
	game, err := b.library.Get(params.StringOpt(req.Params, "id", ""))
	if err != nil {
		respond(w, req, nil, err)
		return
	}
	program := []string{"winecfg"}
	if path := params.StringOpt(req.Params, "path", ""); path != "" {
		if program, err = toolProgram(path); err != nil {
			respond(w, req, nil, err)
			return
		}
		game.Dir = filepath.Dir(path)
	}
	settingUp, _, err := b.runTool(game, "", func(through *compat.Launch) error {
		through.Command = append(slices.Clone(through.Command), program...)
		return nil
	})
	respond(w, req, map[string]any{"settingUp": settingUp}, err)
}

func toolProgram(path string) ([]string, error) {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".exe", ".msi", ".bat", ".cmd", ".reg":
	default:
		return nil, errors.New("only .exe, .msi, .bat, .cmd and .reg files can be run")
	}
	if info, err := os.Stat(path); err != nil {
		return nil, err
	} else if !info.Mode().IsRegular() {
		return nil, errors.New("this is not a file")
	}
	return install.Program(path), nil
}

// runTool leaves it to complete what is called through the runner. The output goes to the game's logs, or to spare
// when these are off.
func (b *Backend) runTool(game library.Game, spare string, complete func(*compat.Launch) error) (settingUp bool, output string, err error) {
	if game.Platform != library.Windows || game.Launcher != "" {
		return false, "", errors.New("this is not a Windows game that starts from here")
	}
	if _, running := b.runner.Running()[game.ID]; running {
		return false, "", errGameRunning
	}
	through, err := b.compat.Prepare(b.ctx, game)
	if err != nil {
		return false, "", err
	}
	if err := complete(&through); err != nil {
		return false, "", err
	}
	game.Env = through.Env
	output, err = b.runner.RunWithOutput(toolKey(game.ID), game, through.Command, spare)
	if errors.Is(err, runner.ErrRunning) {
		return false, "", errToolRunning
	}
	if err == nil {
		go b.keepAwake()
		b.publishGames()
	}
	return through.New, output, err
}
