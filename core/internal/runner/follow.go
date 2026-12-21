package runner

import (
	"errors"
	"fmt"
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
	// awaitCommand is for games that another launcher starts, which are no children of ours.
	awaitCommand = "await-game"
	statusFD     = 3
	killInterval = 100 * time.Millisecond
)

// MaybeFollowAndExit has to run before anything else in main. Launch starts this binary again with followCommand, and
// that process stays with the game whether the app is running or not.
func MaybeFollowAndExit() {
	switch {
	case len(os.Args) >= 4 && os.Args[1] == followCommand:
		follow(os.Args[2], os.Args[3], os.Args[4:])
	case len(os.Args) >= 5 && os.Args[1] == awaitCommand:
		await(os.Args[2], os.Args[3], os.Args[4], os.Args[5:])
	default:
		return
	}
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
	closeLog := func() {}
	if err == nil {
		var out *os.File
		out, closeLog, err = capLog(os.Stdout, logLimit)
		os.Stdout, os.Stderr = out, out
	}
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
	closeLog()
	writeEnd(endFile, 0)
}

const (
	// logLimit keeps a game that writes a lot from filling the disk.
	logLimit      = 10 << 20
	logDrainLimit = 2 * time.Second
)

// capLog puts a pipe between the game and its log file, which takes the first limit bytes and drops the rest. The game
// writes to out, and closeLog waits for what is left in the pipe once the game is gone.
func capLog(log *os.File, limit int64) (out *os.File, closeLog func(), err error) {
	info, err := log.Stat()
	if err != nil || !info.Mode().IsRegular() {
		return log, func() {}, nil
	}
	read, write, err := os.Pipe()
	if err != nil {
		return nil, nil, err
	}
	done := make(chan struct{})
	go func() {
		defer close(done)
		defer read.Close()
		written, _ := io.Copy(log, io.LimitReader(read, max(0, limit-info.Size())))
		if dropped, _ := io.Copy(io.Discard, read); dropped > 0 {
			_, _ = fmt.Fprintf(log, "\n[%d more bytes left out after %d MB]\n", dropped, (info.Size()+written)>>20)
		}
	}()
	return write, func() {
		_ = write.Close()
		// A process outside the game can still hold the pipe, and the end of the game is not held up for it.
		select {
		case <-done:
		case <-time.After(logDrainLimit):
		}
	}, nil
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

// writeEnd also keeps how long there was no game yet, which is not time played.
func writeEnd(path string, waited time.Duration) {
	_ = os.WriteFile(path, fmt.Appendf(nil, "%s %d %d", bootID(), awakeTime(), waited), 0o600)
}

// readEnd is when a game ended in awakeTime of the given boot.
func readEnd(path, boot string) (at, waited time.Duration, ok bool) {
	data, err := os.ReadFile(path)
	if err != nil {
		return 0, 0, false
	}
	endBoot := ""
	// Versions before 0.2 did not write how long they waited.
	read, _ := fmt.Sscan(string(data), &endBoot, (*int64)(&at), (*int64)(&waited))
	return at, waited, read >= 2 && endBoot == boot
}
