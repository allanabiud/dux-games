// Package runner starts games and follows them until every process they started is gone.
package runner

import (
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/allanabiud/dux-games/core/internal/library"
)

var (
	ErrRunning       = errors.New("the game is already running")
	ErrNotRunning    = errors.New("the game is not running")
	ErrNotExecutable = errors.New("the file is not marked as executable")
)

type session struct {
	pid     int
	ticks   string
	started time.Time
	credit  time.Time
}

type Runner struct {
	// SaveLogs tells whether to keep what the next game prints.
	SaveLogs func() bool

	logDir    string
	stateFile string
	endDir    string
	// played gets the seconds since the last report; ended is true when the game is gone.
	played func(id string, seconds int64, ended bool)

	mu       sync.Mutex
	sessions map[string]*session
}

func New(stateDir string, played func(id string, seconds int64, ended bool)) *Runner {
	return &Runner{
		SaveLogs:  func() bool { return false },
		logDir:    filepath.Join(stateDir, "logs"),
		stateFile: filepath.Join(stateDir, "running.json"),
		endDir:    filepath.Join(stateDir, "ended"),
		played:    played,
		sessions:  map[string]*session{},
	}
}

// Launch starts the game itself, or the command that runs it when there is one.
func (r *Runner) Launch(g library.Game, command ...string) error {
	args, err := library.SplitArgs(g.Args)
	if err != nil {
		return err
	}
	info, err := os.Stat(g.Exec)
	if err != nil {
		return fmt.Errorf("cannot start %s: %w", g.Name, err)
	}
	if len(command) == 0 && info.Mode()&0o111 == 0 {
		return ErrNotExecutable
	}

	return r.Run(g.ID, g, slices.Concat(command, []string{g.Exec}, args))
}

// Run follows a command under a name of its own, with the folder, variables and logs of the game.
func (r *Runner) Run(key string, g library.Game, argv []string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.sessions[key] != nil {
		return ErrRunning
	}
	if err := os.MkdirAll(r.endDir, 0o700); err != nil {
		return err
	}
	_ = os.Remove(r.endFile(key))
	pid, err := r.start(key, g, argv)
	if err != nil {
		return fmt.Errorf("cannot start %s: %w", g.Name, err)
	}
	now := time.Now()
	s := &session{pid: pid, ticks: startTicks(pid), started: now, credit: now}
	r.sessions[key] = s
	r.save()
	return nil
}

func (r *Runner) endFile(id string) string { return filepath.Join(r.endDir, id) }

// start returns the process that follows the game, once the game itself is running.
func (r *Runner) start(key string, g library.Game, argv []string) (int, error) {
	status, childStatus, err := os.Pipe()
	if err != nil {
		return 0, err
	}
	defer status.Close()

	// This path keeps working when an update replaces the binary.
	cmd := exec.Command("/proc/self/exe", append([]string{followCommand, r.endFile(key)}, argv...)...)
	cmd.Args[0] = "dgames"
	cmd.Dir = g.Dir
	cmd.Env = environment(g.Env)
	if r.SaveLogs() {
		out, err := r.newLog(g, argv)
		if err != nil {
			return 0, err
		}
		defer out.Close()
		cmd.Stdout, cmd.Stderr = out, out
	}
	cmd.ExtraFiles = []*os.File{childStatus}
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	err = cmd.Start()
	_ = childStatus.Close()
	if err != nil {
		return 0, err
	}
	if failure, _ := io.ReadAll(status); len(failure) > 0 {
		_ = cmd.Wait()
		return 0, errors.New(string(failure))
	}
	go func() {
		_ = cmd.Wait()
		r.ended(key)
	}()
	return cmd.Process.Pid, nil
}

func environment(extra map[string]string) []string {
	var env []string
	for _, entry := range os.Environ() {
		if !strings.HasPrefix(entry, "DGAMES_") {
			env = append(env, entry)
		}
	}
	for key, value := range extra {
		env = append(env, key+"="+value)
	}
	return env
}

func (r *Runner) ended(id string) {
	r.mu.Lock()
	s := r.sessions[id]
	delete(r.sessions, id)
	seconds := s.take()
	r.save()
	_ = os.Remove(r.endFile(id))
	r.mu.Unlock()
	r.played(id, seconds, true)
}

func (s *session) take() int64 {
	seconds := int64(time.Since(s.credit).Seconds())
	s.credit = s.credit.Add(time.Duration(seconds) * time.Second)
	return seconds
}

// Stop asks the game to quit, or kills it when force is set.
func (r *Runner) Stop(id string, force bool) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	s := r.sessions[id]
	if s == nil {
		return ErrNotRunning
	}
	signal := syscall.SIGTERM
	if force {
		signal = syscall.SIGUSR1
	}
	if err := syscall.Kill(s.pid, signal); err != nil && !errors.Is(err, syscall.ESRCH) {
		return err
	}
	return nil
}

// Running maps each running game to when it was started, in unix seconds.
func (r *Runner) Running() map[string]int64 {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := make(map[string]int64, len(r.sessions))
	for id, s := range r.sessions {
		out[id] = s.started.Unix()
	}
	return out
}

// Flush reports the time played so far. Games keep running when the app goes away.
func (r *Runner) Flush() {
	r.mu.Lock()
	pending := map[string]int64{}
	for id, s := range r.sessions {
		pending[id] = s.take()
	}
	if len(pending) > 0 {
		r.save()
	}
	r.mu.Unlock()
	for id, seconds := range pending {
		r.played(id, seconds, false)
	}
}
