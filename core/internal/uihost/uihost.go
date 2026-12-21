// Package uihost stands between the app and its UI process, so that the UI and its memory can go away while the app
// stays in the tray. The app itself quits together with the process it started.
package uihost

import (
	"errors"
	"os"
	"os/exec"
	"os/signal"
	"runtime"
	"slices"
	"strings"
	"syscall"

	"github.com/duxlabs-dev/dux-go/ipc"
	"github.com/duxlabs-dev/dux-go/log"
	"github.com/duxlabs-dev/dux-go/qtruntime"
)

const (
	// hiddenExit is what the UI quits with when only the window should go. Backend.qml uses the same number.
	hiddenExit  = 75
	socketEnv   = "DGAMES_SOCKET"
	childEnv    = "DGAMES_UI_CHILD"
	hiddenEnv   = "DGAMES_START_HIDDEN"
	selectedEnv = "DGAMES_SELECTED"
)

func MaybeRunAndExit() {
	if len(os.Args) < 2 || os.Args[1] != qtruntime.Subcommand || os.Getenv(socketEnv) == "" || os.Getenv(childEnv) != "" {
		return
	}
	os.Exit(run(os.Getenv(socketEnv), os.Getenv(hiddenEnv) == "1"))
}

func run(socket string, hidden bool) int {
	// Pdeathsig follows the thread that started the process.
	runtime.LockOSThread()
	signals := make(chan os.Signal, 4)
	signal.Notify(signals, syscall.SIGTERM, syscall.SIGINT)
	selected := ""
	for {
		if hidden {
			var ok bool
			if selected, ok = waitForShow(socket, signals); !ok {
				return 0
			}
		}
		code := runUI(selected, signals)
		if code != hiddenExit {
			return code
		}
		hidden = true
	}
}

func runUI(selected string, signals <-chan os.Signal) int {
	cmd := exec.Command("/proc/self/exe", os.Args[1:]...)
	cmd.Args[0] = os.Args[0]
	cmd.Env = childEnviron(os.Environ(), selected)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	cmd.SysProcAttr = &syscall.SysProcAttr{Pdeathsig: syscall.SIGTERM}
	if err := cmd.Start(); err != nil {
		log.Errorf("starting the UI: %v", err)
		return 1
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	for {
		select {
		case sig := <-signals:
			_ = cmd.Process.Signal(sig)
		case err := <-done:
			var exit *exec.ExitError
			if errors.As(err, &exit) && !exit.Exited() {
				return 128 + int(exit.Sys().(syscall.WaitStatus).Signal())
			}
			return cmd.ProcessState.ExitCode()
		}
	}
}

func childEnviron(env []string, selected string) []string {
	env = slices.DeleteFunc(slices.Clone(env), func(entry string) bool {
		return strings.HasPrefix(entry, hiddenEnv+"=") || strings.HasPrefix(entry, selectedEnv+"=")
	})
	return append(env, childEnv+"=1", selectedEnv+"="+selected)
}

// waitForShow returns the game to select, or false when the app is going away.
func waitForShow(socket string, signals <-chan os.Signal) (string, bool) {
	client, err := ipc.Dial(socket)
	if err != nil {
		return "", false
	}
	defer client.Close()
	type answer struct {
		selected string
		ok       bool
	}
	answers := make(chan answer, 1)
	go func() {
		resp, err := client.Call(ipc.Request{ID: 1, Method: "ui.wait"})
		if err != nil || resp.Error != "" || resp.Result == nil {
			answers <- answer{}
			return
		}
		result, _ := (*resp.Result).(map[string]any)
		selected, _ := result["selected"].(string)
		answers <- answer{selected, true}
	}()
	select {
	case <-signals:
		return "", false
	case a := <-answers:
		return a.selected, a.ok
	}
}
