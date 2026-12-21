package runner

import (
	"encoding/json"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type report struct {
	seconds int64
	ended   bool
}

func restarted(t *testing.T, stateDir string, change func(*record)) (*Runner, chan report) {
	t.Helper()
	reports := make(chan report, 4)
	r := New(stateDir, func(_ string, seconds int64, ended bool) { reports <- report{seconds, ended} })
	data, err := os.ReadFile(r.stateFile)
	require.NoError(t, err)
	records := map[string]record{}
	require.NoError(t, json.Unmarshal(data, &records))
	rec := records["g"]
	change(&rec)
	data, err = json.Marshal(map[string]record{"g": rec})
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(r.stateFile, data, 0o600))
	r.Resume()
	return r, reports
}

func TestResumeCountsTheTimeInBetween(t *testing.T) {
	for name, body := range map[string]string{
		"game":                   "#!/bin/sh\nexec sleep 60\n",
		"launcher gone meantime": "#!/bin/sh\nsleep 60 &\n",
	} {
		t.Run(name, func(t *testing.T) {
			first, g, ended := setup(t, body, 0o755)
			require.NoError(t, first.Launch(g))
			time.Sleep(200 * time.Millisecond)

			r, reports := restarted(t, g.Dir, func(rec *record) { rec.Counted -= 90 * time.Second })
			assert.Equal(t, first.Running(), r.Running())
			assert.ErrorIs(t, r.Launch(g), ErrRunning)
			r.Flush()
			assert.Equal(t, report{90, false}, <-reports)

			require.NoError(t, r.Stop("g", false))
			waitEnd(t, ended)
			assert.True(t, (<-reports).ended)
			assert.Empty(t, r.Running())
		})
	}
}

func TestResumeLeavesOtherProcessesAlone(t *testing.T) {
	for name, change := range map[string]func(*record){
		"number used again": func(rec *record) { rec.Ticks = "1" },
		"before a reboot":   func(rec *record) { rec.Boot = "other" },
		"every process":     func(rec *record) { rec.PID = 1 },
	} {
		t.Run(name, func(t *testing.T) {
			first, g, ended := setup(t, "#!/bin/sh\nexec sleep 60\n", 0o755)
			require.NoError(t, first.Launch(g))
			r, _ := restarted(t, g.Dir, change)
			assert.Empty(t, r.Running())
			require.NoError(t, first.Stop("g", true))
			waitEnd(t, ended)
		})
	}
}

func TestResumeAfterTheGameEnded(t *testing.T) {
	first, g, ended := setup(t, "#!/bin/sh\nexit 0\n", 0o755)
	require.NoError(t, first.Launch(g))
	waitEnd(t, ended)
	r := New(g.Dir, func(string, int64, bool) { t.Error("nothing should be reported") })
	r.Resume()
	assert.Empty(t, r.Running())
}

func TestResumeCountsAGameThatEndedMeanwhile(t *testing.T) {
	first, g, ended := setup(t, "#!/bin/sh\nexec sleep 60\n", 0o755)
	require.NoError(t, first.Launch(g))
	data, err := os.ReadFile(first.stateFile)
	require.NoError(t, err)
	records := map[string]record{}
	require.NoError(t, json.Unmarshal(data, &records))
	require.NoError(t, first.Stop("g", false))
	waitEnd(t, ended)

	// What a crashed app leaves behind, read after a reboot.
	require.NoError(t, os.WriteFile(first.stateFile, data, 0o600))
	at := records["g"].Counted + 45*time.Second
	require.NoError(t, os.WriteFile(first.endFile("g"), fmt.Appendf(nil, "%s %d", records["g"].Boot, at), 0o600))
	r, reports := restarted(t, g.Dir, func(rec *record) { rec.PID = 1 << 30 })
	assert.Equal(t, report{45, true}, <-reports)
	assert.Empty(t, r.Running())
	assert.NoFileExists(t, r.endFile("g"))
}
