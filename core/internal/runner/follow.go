package runner

import (
	"errors"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"golang.org/x/sys/unix"
)

// followCommand makes this binary the parent of one game instead of the app.
const (
	followCommand = "follow-game"
	statusFD      = 3
	killInterval  = 100 * time.Millisecond
)

// MaybeFollowAndExit has to run before anything else in main. Launch starts this binary again with followCommand, and
// that process stays with the game whether the app is running or not.
func MaybeFollowAndExit() {
	if len(os.Args) < 4 || os.Args[1] != followCommand {
		return
	}
	follow(os.Args[2], os.Args[3], os.Args[4:])
	os.Exit(0)
}

// follow writes down when the last process of the game is gone.
func follow(endFile, game string, args []string) {
	unix.CloseOnExec(statusFD)
	status := os.NewFile(statusFD, "status")
	signals := make(chan os.Signal, 8)
	signal.Notify(signals, unix.SIGTERM, unix.SIGUSR1, unix.SIGINT, unix.SIGHUP)

	// Processes that detach from their parent come to this one instead of init.
	err := unix.Prctl(unix.PR_SET_CHILD_SUBREAPER, 1, 0, 0, 0)
	if err == nil {
		err = startGame(game, args)
	}
	if err != nil {
		_, _ = io.WriteString(status, err.Error())
		return
	}
	_ = status.Close()

	go func() {
		for sig := range signals {
			if sig == unix.SIGUSR1 {
				killAll()
				return
			}
			signalAll(unix.SIGTERM)
		}
	}()
	for {
		_, err := unix.Wait4(-1, nil, 0, nil)
		if err != nil && !errors.Is(err, unix.EINTR) {
			break
		}
	}
	writeEnd(endFile)
}

func startGame(game string, args []string) error {
	cmd := gameCommand(game, args)
	err := cmd.Start()
	if errors.Is(err, unix.ENOEXEC) {
		err = gameCommand("/bin/sh", append([]string{game}, args...)).Start()
	}
	return err
}

func gameCommand(game string, args []string) *exec.Cmd {
	cmd := exec.Command(game, args...)
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	return cmd
}

// killAll keeps going, since processes can start others while they are being killed.
func killAll() {
	for {
		signalAll(unix.SIGKILL)
		time.Sleep(killInterval)
	}
}

func signalAll(sig unix.Signal) {
	for _, pid := range descendants(os.Getpid()) {
		_ = unix.Kill(pid, sig)
	}
}

func descendants(root int) []int {
	children := map[int][]int{}
	stats, _ := filepath.Glob("/proc/[0-9]*/stat")
	for _, path := range stats {
		data, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		pid, _ := strconv.Atoi(filepath.Base(filepath.Dir(path)))
		if fields := statFields(string(data)); len(fields) > 1 {
			parent, _ := strconv.Atoi(fields[1])
			children[parent] = append(children[parent], pid)
		}
	}
	var found []int
	for queue := children[root]; len(queue) > 0; queue = queue[1:] {
		found = append(found, queue[0])
		queue = append(queue, children[queue[0]]...)
	}
	return found
}

// statFields skips the process name, which may itself hold spaces and parentheses.
func statFields(stat string) []string {
	return strings.Fields(stat[strings.LastIndexByte(stat, ')')+1:])
}

func writeEnd(path string) {
	_ = os.WriteFile(path, []byte(bootID()+" "+strconv.FormatInt(int64(awakeTime()), 10)), 0o600)
}

// readEnd is when a game ended in awakeTime of the given boot.
func readEnd(path, boot string) (time.Duration, bool) {
	data, err := os.ReadFile(path)
	if err != nil {
		return 0, false
	}
	endBoot, at, _ := strings.Cut(string(data), " ")
	ns, err := strconv.ParseInt(at, 10, 64)
	return time.Duration(ns), err == nil && endBoot == boot
}
