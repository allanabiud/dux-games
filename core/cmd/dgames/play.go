package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"slices"
	"strings"
	"syscall"
	"time"

	"github.com/allanabiud/dux-games/core/internal/backend"
	"github.com/allanabiud/dux-games/core/internal/launchers"
	"github.com/duxlabs-dev/dux-go/ipc"
	"github.com/spf13/cobra"
	"golang.org/x/sys/unix"
)

const (
	startLimit    = 20 * time.Second
	startInterval = 250 * time.Millisecond
)

var playCmd = &cobra.Command{
	Use:   launchers.PlayCommand + " <game id>",
	Short: "Start a game of the library and wait until it ended",
	Long:  "Start a game of the library and wait until it ended. Steam uses this for the games added to it.",
	Args:  cobra.ExactArgs(1),
	RunE:  func(_ *cobra.Command, args []string) error { return play(args[0]) },
}

func play(id string) error {
	socket, err := runningSocket()
	if err != nil {
		if socket, err = startHidden(); err != nil {
			return err
		}
	}
	// Caught before the start, so that the game cannot stay behind.
	signals := make(chan os.Signal, 2)
	signal.Notify(signals, syscall.SIGTERM, syscall.SIGINT, syscall.SIGHUP)
	env := map[string]string{}
	for _, name := range backend.SteamEnv {
		if value, ok := os.LookupEnv(name); ok {
			env[name] = value
		}
	}
	result, err := ask(socket, "games.launch", map[string]any{"id": id, "env": env, "stopWith": os.Getpid()})
	if err == nil && result["needsExecutable"] == true {
		err = errors.New("the game is not marked as executable, start it from the library once")
	}
	if err != nil {
		// Whoever started this from Steam sees no message, so at least the library opens.
		_, _ = ask(socket, "ui.show", nil)
		return err
	}
	pid, _ := result["pid"].(float64)
	go stopOnSignal(int(pid), signals)
	return waitGone(int(pid))
}

// stopOnSignal does what Stop in the app does, which may have quit by then. Asked again, it kills the game.
func stopOnSignal(pid int, signals <-chan os.Signal) {
	stop := syscall.SIGTERM
	for range signals {
		if pid > 1 {
			_ = syscall.Kill(pid, stop)
		}
		stop = syscall.SIGUSR1
	}
}

// waitGone does not need the app, which can be closed while the game goes on.
func waitGone(pid int) error {
	if pid <= 1 {
		return nil
	}
	fd, err := unix.PidfdOpen(pid, 0)
	if errors.Is(err, unix.ESRCH) {
		return nil
	}
	if err != nil {
		return err
	}
	defer unix.Close(fd)
	for {
		_, err := unix.Poll([]unix.PollFd{{Fd: int32(fd), Events: unix.POLLIN}}, -1)
		if !errors.Is(err, unix.EINTR) {
			return err
		}
	}
}

func ask(socket, method string, params map[string]any) (map[string]any, error) {
	client, err := ipc.Dial(socket)
	if err != nil {
		return nil, err
	}
	defer client.Close()
	resp, err := client.Call(ipc.Request{ID: 1, Method: method, Params: params})
	if err != nil {
		return nil, err
	}
	if resp.Error != "" {
		return nil, errors.New(resp.Error)
	}
	if resp.Result == nil {
		return nil, nil
	}
	result, _ := (*resp.Result).(map[string]any)
	return result, nil
}

// startHidden starts the app without its window. Steam takes a game for running while anything it started does, so
// the app goes to systemd where there is one.
func startHidden() (string, error) {
	program, err := os.Executable()
	if err != nil {
		return "", err
	}
	run := []string{program, "run", "--hidden"}
	env := outsideSteam(os.Environ())
	if err := throughSystemd(run, env).Run(); err != nil {
		cmd := exec.Command(run[0], run[1:]...)
		cmd.Env = env
		cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
		if err := cmd.Start(); err != nil {
			return "", fmt.Errorf("starting %s: %w", appID, err)
		}
	}
	for begun := time.Now(); time.Since(begun) < startLimit; time.Sleep(startInterval) {
		if socket, err := runningSocket(); err == nil {
			return socket, nil
		}
	}
	return "", errors.New("timed out waiting for " + appID + " to start")
}

func throughSystemd(run, env []string) *exec.Cmd {
	// Games outlive the app, so only the app itself ends with the unit.
	args := []string{"--user", "--quiet", "--collect", "--property=KillMode=process"}
	for _, entry := range env {
		if name, _, ok := strings.Cut(entry, "="); ok && name != "" && !strings.ContainsAny(entry, "\n") {
			args = append(args, "--setenv="+entry)
		}
	}
	cmd := exec.Command("systemd-run", append(append(args, "--"), run...)...)
	cmd.Env = env
	return cmd
}

// outsideSteam undoes what Steam set for the programs it starts.
func outsideSteam(env []string) []string {
	clean := []string{}
	original := map[string]string{}
	for _, entry := range env {
		name, value, _ := strings.Cut(entry, "=")
		switch {
		case name == "SYSTEM_PATH", name == "SYSTEM_LD_LIBRARY_PATH":
			original[strings.TrimPrefix(name, "SYSTEM_")] = value
		case slices.Contains(backend.SteamEnv, name), name == "LD_LIBRARY_PATH" && os.Getenv("SteamClientLaunch") != "":
		case strings.HasPrefix(name, "STEAM_"), strings.HasPrefix(name, "Steam"), strings.HasPrefix(name, "PRESSURE_VESSEL"):
		default:
			clean = append(clean, entry)
		}
	}
	for name, value := range original {
		clean = slices.DeleteFunc(clean, func(entry string) bool { return strings.HasPrefix(entry, name+"=") })
		if value != "" {
			clean = append(clean, name+"="+value)
		}
	}
	return clean
}
