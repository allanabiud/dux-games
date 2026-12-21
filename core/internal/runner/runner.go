// Package runner starts games in their own session and follows them until every process in it is gone.
package runner

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/allanabiud/dux-games/core/internal/library"
	"github.com/duxlabs-dev/dux-go/log"
)

var (
	ErrRunning       = errors.New("the game is already running")
	ErrNotRunning    = errors.New("the game is not running")
	ErrNotExecutable = errors.New("the file is not marked as executable")
)

// Launch scripts can leave a game behind for hours, so it is checked rarely until someone asks it to stop.
const (
	quietPoll = 2 * time.Second
	stopPoll  = 250 * time.Millisecond
)

type session struct {
	pid     int
	ticks   string
	started time.Time
	credit  time.Time
	stop    chan struct{}
	asked   bool
}

type Runner struct {
	logDir    string
	stateFile string
	// played gets the seconds since the last report; ended is true when the game is gone.
	played func(id string, seconds int64, ended bool)

	mu       sync.Mutex
	sessions map[string]*session
}

func New(stateDir string, played func(id string, seconds int64, ended bool)) *Runner {
	return &Runner{
		logDir:    filepath.Join(stateDir, "logs"),
		stateFile: filepath.Join(stateDir, "running.json"),
		played:    played,
		sessions:  map[string]*session{},
	}
}

func (r *Runner) Launch(g library.Game) error {
	args, err := library.SplitArgs(g.Args)
	if err != nil {
		return err
	}
	info, err := os.Stat(g.Exec)
	if err != nil {
		return fmt.Errorf("cannot start %s: %w", g.Name, err)
	}
	if info.Mode()&0o111 == 0 {
		return ErrNotExecutable
	}

	r.mu.Lock()
	defer r.mu.Unlock()
	if r.sessions[g.ID] != nil {
		return ErrRunning
	}
	if err := os.MkdirAll(r.logDir, 0o700); err != nil {
		return err
	}
	out, err := os.Create(filepath.Join(r.logDir, g.ID+".log"))
	if err != nil {
		return err
	}
	defer out.Close()

	cmd := command(g, args, out)
	err = cmd.Start()
	if errors.Is(err, syscall.ENOEXEC) {
		g.Exec, args = "/bin/sh", append([]string{g.Exec}, args...)
		cmd = command(g, args, out)
		err = cmd.Start()
	}
	if err != nil {
		return fmt.Errorf("cannot start %s: %w", g.Name, err)
	}
	now := time.Now()
	s := &session{pid: cmd.Process.Pid, ticks: startTicks(cmd.Process.Pid), started: now, credit: now, stop: make(chan struct{})}
	r.sessions[g.ID] = s
	r.save()
	go r.follow(g.ID, s, cmd)
	return nil
}

func command(g library.Game, args []string, out *os.File) *exec.Cmd {
	cmd := exec.Command(g.Exec, args...)
	cmd.Dir = g.Dir
	cmd.Env = environment(g.Env)
	cmd.Stdout, cmd.Stderr = out, out
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	return cmd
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

// follow outlives the process it started, which is nil for a resumed game: launch scripts often leave the game behind in the same group.
func (r *Runner) follow(id string, s *session, cmd *exec.Cmd) {
	if cmd != nil {
		if err := cmd.Wait(); err != nil {
			log.Infof("game %s: %v", id, err)
		}
	}
	poll, stop := quietPoll, s.stop
	for groupAlive(s.pid) {
		select {
		case <-stop:
			poll, stop = stopPoll, nil
		case <-time.After(poll):
		}
	}
	r.mu.Lock()
	delete(r.sessions, id)
	seconds := s.take()
	r.save()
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
	if !s.asked {
		s.asked = true
		close(s.stop)
	}
	signal := syscall.SIGTERM
	if force {
		signal = syscall.SIGKILL
	}
	if err := syscall.Kill(-s.pid, signal); err != nil && !errors.Is(err, syscall.ESRCH) {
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

func groupAlive(pgid int) bool {
	err := syscall.Kill(-pgid, 0)
	if err != nil && !errors.Is(err, syscall.EPERM) {
		return false
	}
	return !onlyZombies(pgid)
}

// onlyZombies tells a group of exited processes nobody collected, which still takes signals, from a live one.
func onlyZombies(pgid int) bool {
	stats, _ := filepath.Glob("/proc/[0-9]*/stat")
	found := false
	for _, path := range stats {
		data, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		state, group, ok := parseStat(string(data))
		if !ok || group != pgid {
			continue
		}
		if state != "Z" && state != "X" {
			return false
		}
		found = true
	}
	return found
}

// parseStat skips the process name, which may itself hold spaces and parentheses.
func parseStat(stat string) (state string, group int, ok bool) {
	fields := strings.Fields(stat[strings.LastIndexByte(stat, ')')+1:])
	if len(fields) < 3 {
		return "", 0, false
	}
	group, err := strconv.Atoi(fields[2])
	return fields[0], group, err == nil
}
