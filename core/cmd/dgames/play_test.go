package main

import (
	"os/exec"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestOutsideSteam(t *testing.T) {
	t.Setenv("SteamClientLaunch", "1")
	assert.ElementsMatch(t, []string{"HOME=/home/me", "PATH=/usr/bin", "LANG=C"}, outsideSteam([]string{
		"HOME=/home/me", "PATH=/steam/bin:/usr/bin", "SYSTEM_PATH=/usr/bin", "LD_LIBRARY_PATH=/steam/lib", "SYSTEM_LD_LIBRARY_PATH=",
		"LD_PRELOAD=/steam/overlay.so", "SteamAppId=1", "STEAM_RUNTIME=/steam", "LANG=C",
	}))
}

func TestWaitGone(t *testing.T) {
	require.NoError(t, waitGone(0))
	cmd := exec.Command("sleep", "0.3")
	require.NoError(t, cmd.Start())
	exited := make(chan error, 1)
	go func() { exited <- cmd.Wait() }()
	begun := time.Now()
	require.NoError(t, waitGone(cmd.Process.Pid))
	assert.Greater(t, time.Since(begun), 200*time.Millisecond)
	require.NoError(t, <-exited)
}
