package runner

import (
	"os"
	"os/signal"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"golang.org/x/sys/unix"
)

// A launcher may have to start, log in and update the game first.
const awaitLimit = 10 * time.Minute

var awaitInterval = time.Second

// await starts another launcher and stays until the game it was asked for has come and gone.
func await(endFile, process, launcher string, args []string) {
	unix.CloseOnExec(statusFD)
	status := os.NewFile(statusFD, "status")
	signals := make(chan os.Signal, 8)
	signal.Notify(signals, unix.SIGTERM, unix.SIGUSR1, unix.SIGINT, unix.SIGHUP)
	game, err := regexp.Compile(process)
	cmd := gameCommand(launcher, args)
	if err == nil {
		err = cmd.Start()
	}
	if err != nil {
		_, _ = status.WriteString(err.Error())
		return
	}
	_ = status.Close()
	go func() { _ = cmd.Wait() }()

	begun := time.Now()
	found := []int{}
	for len(found) == 0 {
		select {
		case <-signals:
			writeEnd(endFile, time.Since(begun))
			return
		case <-time.After(awaitInterval):
		}
		if time.Since(begun) > awaitLimit {
			writeEnd(endFile, time.Since(begun))
			return
		}
		found = processesLike(game)
	}
	waited := time.Since(begun)

	go func() {
		for sig := range signals {
			end := unix.SIGTERM
			if sig == unix.SIGUSR1 {
				end = unix.SIGKILL
			}
			for _, pid := range processesLike(game) {
				for _, one := range append(descendants(pid), pid) {
					_ = unix.Kill(one, end)
				}
			}
		}
	}()
	// Some games start themselves again, so the last one counts.
	for ; len(found) > 0; found = processesLike(game) {
		for _, pid := range found {
			if fd, err := unix.PidfdOpen(pid, 0); err == nil {
				waitGone(fd)
			}
		}
	}
	writeEnd(endFile, waited)
}

func processesLike(expression *regexp.Regexp) []int {
	paths, _ := filepath.Glob("/proc/[0-9]*/cmdline")
	var found []int
	for _, path := range paths {
		data, err := os.ReadFile(path)
		if err != nil || !expression.MatchString(strings.ReplaceAll(string(data), "\x00", " ")) {
			continue
		}
		pid, _ := strconv.Atoi(filepath.Base(filepath.Dir(path)))
		if pid != os.Getpid() {
			found = append(found, pid)
		}
	}
	slices.Sort(found)
	return found
}
