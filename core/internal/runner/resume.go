package runner

import (
	"encoding/json"
	"errors"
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

// Resume picks up the games an earlier run of the app left behind, and counts what was played since.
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
	missed := map[string]int64{}
	r.mu.Lock()
	for id, rec := range records {
		if watch, ok := rec.open(); ok {
			r.sessions[id] = &session{
				pid:     rec.PID,
				ticks:   rec.Ticks,
				started: time.Unix(rec.Started, 0),
				credit:  time.Now().Add(rec.Counted - awakeTime()),
			}
			go func() {
				waitGone(watch)
				r.ended(id)
			}()
			continue
		}
		if end, waited, ok := readEnd(r.endFile(id), rec.Boot); ok {
			missed[id] = max(0, int64((end - waited - rec.Counted).Seconds()))
		}
		r.ran[id] = time.Since(time.Unix(rec.Started, 0))
		_ = os.Remove(r.endFile(id))
	}
	r.save()
	r.mu.Unlock()
	for id, seconds := range missed {
		r.played(id, seconds, true)
	}
}

// open returns a handle that stays with this very process. The start time rules out another one with the same number.
func (rec record) open() (int, bool) {
	if rec.PID <= 1 || rec.Boot != bootID() {
		return 0, false
	}
	fd, err := unix.PidfdOpen(rec.PID, 0)
	if err != nil {
		return 0, false
	}
	if startTicks(rec.PID) != rec.Ticks {
		_ = unix.Close(fd)
		return 0, false
	}
	return fd, true
}

func waitGone(fd int) {
	defer unix.Close(fd)
	for {
		_, err := unix.Poll([]unix.PollFd{{Fd: int32(fd), Events: unix.POLLIN}}, -1)
		if !errors.Is(err, unix.EINTR) {
			return
		}
	}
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
	fields := statFields(string(data))
	if len(fields) < 20 {
		return ""
	}
	return fields[19]
}
