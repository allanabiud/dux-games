package compat

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"time"

	"github.com/allanabiud/dux-games/core/internal/library"
	"github.com/duxlabs-dev/dux-go/atomicfile"
	"github.com/duxlabs-dev/dux-go/log"
)

const (
	StageDownload = "download"
	StageUnpack   = "unpack"
	StageSetup    = "setup"
	StagePaused   = "paused"
	StageFailed   = "failed"
	StageCancel   = "cancel"

	reportInterval = 500 * time.Millisecond
	umuLimit       = 30 * time.Second
	jobsFile       = "downloads.json"
)

// Download is a build on its way, for the UI.
type Download struct {
	Name  string `json:"name"`
	Stage string `json:"stage"`
	Done  int64  `json:"done"`
	Total int64  `json:"total"`
	// Speed is in bytes per second, or 0 while it is not known.
	Speed int64  `json:"speed"`
	Error string `json:"error"`
}

type job struct {
	Download
	build Build
	// replaces is the build that this one takes the place of once it is ready, and target where it ends up.
	replaces, target string
	cancel           context.CancelFunc
	// done is closed when nothing touches the files of the job any more.
	done chan struct{}

	reported     time.Time
	reportedDone int64
}

type storedJob struct {
	Name    string `json:"name"`
	Project string `json:"project"`
	Size    int64  `json:"size"`
	URL     string `json:"url"`
	SHA256  string `json:"sha256"`
	// Replaces is the build the download updates.
	Replaces string `json:"replaces,omitempty"`
}

func (j *job) active() bool {
	return j.Stage == StageDownload || j.Stage == StageUnpack || j.Stage == StageSetup
}

func (m *Manager) Downloads() []Download {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]Download, 0, len(m.jobs))
	for _, j := range m.jobs {
		out = append(out, j.Download)
	}
	return out
}

// Installing is the name of a build that is being worked on, or empty.
func (m *Manager) Installing() string {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, j := range m.jobs {
		if j.active() {
			return j.Name
		}
	}
	return ""
}

// Install returns once the download is under way. One that was paused or failed goes on. When replaces names a build,
// Replaced is called with it once the new one is ready.
func (m *Manager) Install(ctx context.Context, name, replaces string) error {
	if _, err := exec.LookPath("python3"); err != nil {
		return ErrNoPython
	}
	if m.start(ctx, name) {
		return nil
	}
	builds, err := m.Available(ctx)
	if err != nil {
		return err
	}
	i := slices.IndexFunc(builds, func(b Build) bool { return b.Name == name })
	switch {
	case i < 0:
		return errors.New("there is no build called " + name)
	case m.has(name):
		return errors.New(name + " is already installed")
	}
	m.mu.Lock()
	if m.find(name) == nil {
		j := newJob(builds[i])
		j.replaces = replaces
		m.jobs = append(m.jobs, j)
		m.saveJobs()
	}
	m.mu.Unlock()
	m.start(ctx, name)
	return nil
}

func newJob(build Build) *job {
	return &job{Download: Download{Name: build.Name, Stage: StagePaused, Total: build.Size}, build: build}
}

// start is false when there is no such job. One that is already going is left alone.
func (m *Manager) start(ctx context.Context, name string) bool {
	m.mu.Lock()
	j := m.find(name)
	if j == nil || j.active() || j.Stage == StageCancel {
		m.mu.Unlock()
		return j != nil
	}
	ctx, cancel := context.WithCancel(ctx)
	before, done := j.done, make(chan struct{})
	j.cancel, j.done = cancel, done
	j.Stage, j.Error, j.Speed, j.reported = StageDownload, "", 0, time.Time{}
	m.mu.Unlock()
	m.jobsChanged("")

	go func() {
		defer close(done)
		defer cancel()
		if before != nil {
			<-before
		}
		m.finish(ctx, j, m.install(ctx, j))
	}()
	return true
}

func (m *Manager) finish(ctx context.Context, j *job, err error) {
	m.mu.Lock()
	// Whoever cancelled it has said what becomes of it.
	if ctx.Err() != nil {
		m.mu.Unlock()
		return
	}
	finished := ""
	if err != nil {
		j.Stage, j.Speed, j.Error = StageFailed, 0, err.Error()
	} else {
		finished = j.Name
		m.drop(j)
	}
	m.mu.Unlock()
	if finished != "" {
		m.changed()
	}
	if finished != "" && j.replaces != "" {
		m.Replaced(j.replaces, j.target)
	}
	m.jobsChanged(finished)
}

// Pause keeps what was downloaded. Later stages are short and can only be cancelled.
func (m *Manager) Pause(name string) error {
	m.mu.Lock()
	j := m.find(name)
	if j == nil || j.Stage != StageDownload {
		m.mu.Unlock()
		return errors.New("there is no download to pause")
	}
	j.Stage, j.Speed = StagePaused, 0
	j.cancel()
	m.mu.Unlock()
	m.jobsChanged("")
	return nil
}

// Cancel also drops what was downloaded so far.
func (m *Manager) Cancel(name string) {
	m.mu.Lock()
	j := m.find(name)
	if j == nil || j.Stage == StageCancel {
		m.mu.Unlock()
		return
	}
	j.Stage, j.Speed = StageCancel, 0
	if j.cancel != nil {
		j.cancel()
	}
	done := j.done
	m.mu.Unlock()
	m.jobsChanged("")
	if done != nil {
		<-done
	}
	_ = os.Remove(m.partFile(name))
	m.mu.Lock()
	m.drop(j)
	m.mu.Unlock()
	// During the setup the build is already there, and stays.
	m.changed()
	m.jobsChanged("")
}

// find, drop and saveJobs expect the lock to be held.
func (m *Manager) find(name string) *job {
	for _, j := range m.jobs {
		if j.Name == name {
			return j
		}
	}
	return nil
}

func (m *Manager) drop(gone *job) {
	m.jobs = slices.DeleteFunc(m.jobs, func(j *job) bool { return j == gone })
	m.saveJobs()
}

func (m *Manager) saveJobs() {
	stored := []storedJob{}
	for _, j := range m.jobs {
		stored = append(stored, storedJob{j.build.Name, j.build.Project, j.build.Size, j.build.url, j.build.sha256, j.replaces})
	}
	data, err := json.Marshal(stored)
	if err == nil {
		err = atomicfile.WriteFileMkdir(filepath.Join(m.cacheDir, jobsFile), data, 0o600, 0o700)
	}
	if err != nil {
		log.Warnf("cannot save the downloads: %v", err)
	}
}

// loadJobs brings back what was not done when the app closed, for the user to go on with.
func (m *Manager) loadJobs() {
	data, err := os.ReadFile(filepath.Join(m.cacheDir, jobsFile))
	if err != nil {
		return
	}
	var stored []storedJob
	if err := json.Unmarshal(data, &stored); err != nil {
		log.Warnf("cannot read the downloads: %v", err)
		return
	}
	for _, s := range stored {
		if !validName(s.Name) || m.has(s.Name) {
			continue
		}
		j := newJob(Build{Name: s.Name, Project: s.Project, Size: s.Size, url: s.URL, sha256: s.SHA256})
		j.replaces = s.Replaces
		if info, err := os.Stat(m.partFile(s.Name)); err == nil {
			j.Done = min(info.Size(), s.Size)
		}
		m.jobs = append(m.jobs, j)
	}
}

func (m *Manager) partFile(name string) string { return filepath.Join(m.cacheDir, name+".part") }

func (m *Manager) has(name string) bool {
	return slices.ContainsFunc(m.own(), func(dir string) bool { return isProton(filepath.Join(dir, name)) })
}

func (m *Manager) install(ctx context.Context, j *job) error {
	umu, err := m.needUmu(ctx)
	if err != nil {
		return err
	}
	part := m.partFile(j.Name)
	err = download(ctx, m.Client, j.build.url, j.build.sha256, part, j.build.Size, func(done int64) { m.report(ctx, j, StageDownload, done) })
	if err != nil {
		return err
	}
	release, err := m.hold(ctx)
	if err != nil {
		return err
	}
	defer release()
	m.report(ctx, j, StageUnpack, j.Total)
	dir := m.folder()
	unpacked, target := filepath.Join(dir, temporaryMark+j.Name), filepath.Join(dir, j.Name)
	defer func() { _ = os.RemoveAll(unpacked) }()
	if err := unpackFile(ctx, part, j.build.format(), unpacked); err != nil {
		return err
	}
	entries, err := os.ReadDir(unpacked)
	if err != nil {
		return err
	}
	if len(entries) != 1 || !isProton(filepath.Join(unpacked, entries[0].Name())) {
		return errors.New("the archive does not hold a Proton build")
	}
	if err := os.Rename(filepath.Join(unpacked, entries[0].Name()), target); err != nil {
		return err
	}
	j.target = target
	if err := m.remember(dir); err != nil {
		return err
	}
	_ = os.Remove(part)
	m.report(ctx, j, StageSetup, j.Total)
	// Without it, umu gets the rest when the first game starts.
	if err := m.setup(ctx, umu, target); err != nil {
		log.Warnf("%s: %v", j.Name, err)
	}
	return nil
}

func (m *Manager) hold(ctx context.Context) (release func(), err error) {
	select {
	case m.unpacking <- struct{}{}:
		return func() { <-m.unpacking }, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

// Prepare also gets umu for a Proton build that did not come from here, and DXVK for Wine.
func (m *Manager) Prepare(ctx context.Context, g library.Game) (Launch, error) {
	launch, err := m.prepare(ctx, g)
	if err != nil || !m.UsesDXVK(g) {
		return launch, err
	}
	ctx, cancel := context.WithTimeout(ctx, umuLimit)
	defer cancel()
	if err := m.needDXVK(ctx); err != nil {
		return Launch{}, fmt.Errorf("cannot get DXVK, turn it off for the game or try again: %w", err)
	}
	return launch, m.addDXVK(g, &launch)
}

func (m *Manager) prepare(ctx context.Context, g library.Game) (Launch, error) {
	launch, err := m.Finder.Prepare(g)
	if !errors.Is(err, ErrNoUmu) {
		return launch, err
	}
	if _, err := m.getUmu(ctx); err != nil {
		return Launch{}, err
	}
	return m.Finder.Prepare(g)
}

// needUmu downloads umu when neither the system nor an earlier download has it.
func (m *Manager) needUmu(ctx context.Context) (string, error) {
	release, err := m.hold(ctx)
	if err != nil {
		return "", err
	}
	defer release()
	if umu, err := m.umu(); err == nil {
		return umu, nil
	}
	source := m.umuSource
	part := m.partFile(source.Name)
	if err := download(ctx, m.Client, source.url, source.sha256, part, source.Size, func(int64) {}); err != nil {
		return "", err
	}
	if err := unpackFile(ctx, part, plainTar, m.umuDir); err != nil {
		return "", err
	}
	_ = os.Remove(part)
	return m.umu()
}

// unpackFile leaves a folder that only exists when all of it worked.
func unpackFile(ctx context.Context, archive, format, dir string) error {
	file, err := os.Open(archive)
	if err != nil {
		return err
	}
	defer file.Close()
	temporary := dir + ".new"
	if err := os.RemoveAll(temporary); err != nil {
		return err
	}
	defer func() { _ = os.RemoveAll(temporary) }()
	if err := extract(ctx, file, format, temporary); err != nil {
		return err
	}
	if err := os.RemoveAll(dir); err != nil {
		return err
	}
	return os.Rename(temporary, dir)
}

// report leaves out most of the steps within a stage, which would keep the UI busy.
func (m *Manager) report(ctx context.Context, j *job, stage string, done int64) {
	m.mu.Lock()
	now := time.Now()
	since := now.Sub(j.reported)
	if ctx.Err() != nil || j.Stage == stage && since < reportInterval {
		m.mu.Unlock()
		return
	}
	if stage != StageDownload {
		j.Speed = 0
	} else if !j.reported.IsZero() && done > j.reportedDone {
		speed := int64(float64(done-j.reportedDone) / since.Seconds())
		if j.Speed > 0 {
			speed = (j.Speed*3 + speed) / 4
		}
		j.Speed = speed
	}
	j.Stage, j.Done, j.reported, j.reportedDone = stage, done, now, done
	m.mu.Unlock()
	m.jobsChanged("")
}
