package runner

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/duxlabs-dev/dux-go/atomicfile"
	"github.com/duxlabs-dev/dux-go/log"
	"golang.org/x/sys/unix"
)

// record is what it takes to find a game again after the app was restarted.
type record struct {
	Boot    string        `json:"boot"`
	PID     int           `json:"pid"`
	Ticks   string        `json:"ticks"`
	Started int64         `json:"started"`
	Counted time.Duration `json:"counted"`
}

// Resume picks up the games an earlier run of the app left behind, with the time played since.
func (r *Runner) Resume() {
	data, err := os.ReadFile(r.stateFile)
	if err != nil {
		return
	}
	records := map[string]record{}
	if err := json.Unmarshal(data, &records); err != nil {
		log.Warnf("cannot read the running games: %v", err)
		return
	}
	boot := bootID()
	r.mu.Lock()
	defer r.mu.Unlock()
	for id, rec := range records {
		if rec.Boot != boot || !rec.alive() {
			continue
		}
		s := &session{
			pid:     rec.PID,
			ticks:   rec.Ticks,
			started: time.Unix(rec.Started, 0),
			credit:  time.Now().Add(rec.Counted - awakeTime()),
			stop:    make(chan struct{}),
		}
		r.sessions[id] = s
		go r.follow(id, s, nil)
	}
	r.save()
}

// alive rules out another process that got the same number. A launcher may be gone while its game still runs.
func (rec record) alive() bool {
	if rec.PID <= 1 || !groupAlive(rec.PID) {
		return false
	}
	ticks := startTicks(rec.PID)
	return ticks == "" || ticks == rec.Ticks
}

// save expects the lock to be held.
func (r *Runner) save() {
	boot, now := bootID(), awakeTime()
	records := make(map[string]record, len(r.sessions))
	for id, s := range r.sessions {
		records[id] = record{Boot: boot, PID: s.pid, Ticks: s.ticks, Started: s.started.Unix(), Counted: now - time.Since(s.credit)}
	}
	data, err := json.Marshal(records)
	if err == nil {
		err = atomicfile.WriteFileMkdir(r.stateFile, data, 0o600, 0o700)
	}
	if err != nil {
		log.Warnf("cannot save the running games: %v", err)
	}
}

func bootID() string {
	data, _ := os.ReadFile("/proc/sys/kernel/random/boot_id")
	return strings.TrimSpace(string(data))
}

// awakeTime is the time since boot without suspends, which stays comparable between runs of the app.
func awakeTime() time.Duration {
	var ts unix.Timespec
	if err := unix.ClockGettime(unix.CLOCK_MONOTONIC, &ts); err != nil {
		return 0
	}
	return time.Duration(ts.Nano())
}

// startTicks is when a process started, or empty when it is gone.
func startTicks(pid int) string {
	data, err := os.ReadFile(fmt.Sprintf("/proc/%d/stat", pid))
	if err != nil {
		return ""
	}
	stat := string(data)
	fields := strings.Fields(stat[strings.LastIndexByte(stat, ')')+1:])
	if len(fields) < 20 {
		return ""
	}
	return fields[19]
}
