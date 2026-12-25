package compat

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/duxlabs-dev/dux-go/atomicfile"
)

const (
	setupLimit = 30 * time.Minute
	setupGrace = 5 * time.Second

	// temporaryMark starts the name of what is half unpacked or half deleted.
	temporaryMark = ".dgames-"

	umuVersion = "1.4.4"
	umuSize    = 430080
	umuSum     = "eb590691841f7fad3fc3ad8fd5db4ccb87849fe7948e62b28ece7a4ee48cc851"
	umuAddress = "https://github.com/Open-Wine-Components/umu-launcher/releases/download/" + umuVersion + "/umu-launcher-" + umuVersion + "-zipapp.tar"
)

var ErrNoPython = errors.New("install Python to play Windows games with Proton")

// Manager installs and removes Proton builds of the app's own.
type Manager struct {
	*Finder
	// Folder is where new builds go. Empty is the app's own folder.
	Folder      func() string
	runnersDir  string
	foldersFile string
	umuDir      string
	cacheDir    string
	defaultFile string
	changed     func()
	jobsChanged func(finished string)
	Client      *http.Client
	api         string
	umuSource   Build
	dxvkSource  Build
	// setup lets umu fetch what a build needs to run, which would otherwise happen unseen at the first start. The
	// build is installed without it too.
	setup func(ctx context.Context, umu, proton string) error

	// unpacking is held by the one download that keeps the disk and processor busy.
	unpacking chan struct{}

	// Replaced is told when an update is ready, with the build it replaces and the new one.
	Replaced func(old, new string)

	mu      sync.Mutex
	builds  []Build
	fetched time.Time
	jobs    []*job
	sizes   map[string]int64
	// dxvkDone is how much of DXVK is downloaded, or -1.
	dxvkDone float64
}

// NewManager calls changed when the runners did, and jobsChanged for every step of a download, with the name of the
// build when it is ready.
func NewManager(dataDir, cacheDir, configDir string, changed func(), jobsChanged func(finished string)) *Manager {
	m := &Manager{
		Finder:      NewFinder(dataDir),
		Folder:      func() string { return "" },
		runnersDir:  filepath.Join(dataDir, "runners"),
		foldersFile: filepath.Join(configDir, "runner-folders"),
		umuDir:      filepath.Join(dataDir, "umu-"+umuVersion),
		cacheDir:    filepath.Join(cacheDir, "downloads"),
		defaultFile: filepath.Join(configDir, "default-runner"),
		changed:     changed,
		jobsChanged: jobsChanged,
		unpacking:   make(chan struct{}, 1),
		Client:      &http.Client{},
		api:         githubAPI,
		umuSource:   Build{Name: "umu", Size: umuSize, url: umuAddress, sha256: umuSum},
		dxvkSource:  Build{Name: "dxvk", Size: dxvkSize, url: dxvkAddress, sha256: dxvkSum},
		setup:       runSetup,
		sizes:       map[string]int64{},
		dxvkDone:    -1,
		Replaced:    func(string, string) {},
	}
	m.ownUmu = filepath.Join(m.umuDir, "umu", umuCommand)
	m.ownDXVK = filepath.Join(dataDir, "dxvk-"+dxvkVersion, "dxvk-"+dxvkVersion)
	if chosen, err := os.ReadFile(m.defaultFile); err == nil {
		m.setChosen(strings.TrimSpace(string(chosen)))
	}
	folders, _ := os.ReadFile(m.foldersFile)
	for _, dir := range strings.Split(string(folders), "\n") {
		if filepath.IsAbs(dir) {
			m.ownDirs = append(m.ownDirs, dir)
		}
	}
	m.loadJobs()
	return m
}

func hasPython() bool {
	_, err := exec.LookPath("python3")
	return err == nil
}

func (m *Manager) folder() string {
	if dir := m.Folder(); filepath.IsAbs(dir) {
		return filepath.Clean(dir)
	}
	return m.runnersDir
}

// remember keeps the builds of a folder in the list after new ones go elsewhere.
func (m *Manager) remember(dir string) error {
	m.Finder.mu.Lock()
	defer m.Finder.mu.Unlock()
	if slices.Contains(m.ownDirs, dir) {
		return nil
	}
	m.ownDirs = append(m.ownDirs, dir)
	return atomicfile.WriteFileMkdir(m.foldersFile, []byte(strings.Join(m.ownDirs[1:], "\n")+"\n"), 0o600, 0o755)
}

func (m *Manager) isOwn(id string) bool { return slices.Contains(m.own(), filepath.Dir(id)) }

type listed struct {
	Runner
	// Project is set for a build downloaded here from one of the projects, which can be updated.
	Project string `json:"project,omitempty"`
	Own     bool   `json:"own"`
	Size    int64  `json:"size"`
	// Runs is the build a choice of the newest stands for now.
	Runs string `json:"runs,omitempty"`
}

// State is everything the UI shows about runners.
func (m *Manager) State() map[string]any {
	runners := m.List()
	out := make([]listed, 0, len(runners))
	for _, r := range runners {
		entry := listed{Runner: r, Own: m.isOwn(r.ID)}
		if entry.Own {
			entry.Size = m.size(r.ID)
			entry.Project = ProjectOf(r.Name)
		}
		out = append(out, entry)
	}
	latest := []listed{}
	for _, p := range projects {
		if id := Resolve(Latest(p.name), runners); id != "" {
			latest = append(latest, listed{Runner: Runner{ID: Latest(p.name), Name: p.name}, Project: p.name, Runs: id})
		}
	}
	dxvk := m.dxvkState(runners)
	m.mu.Lock()
	defer m.mu.Unlock()
	return map[string]any{
		"dxvk":      dxvk,
		"umu":       map[string]any{"from": m.UmuFrom(), "python": hasPython()},
		"runners":   out,
		"latest":    latest,
		"default":   m.DefaultChoice(runners),
		"automatic": m.automatic(runners),
		"chosen":    m.chosenRunner(),
		"vulkan":    m.hasVulkan(),
		"graphics":  CheckGraphics(),
	}
}

func (m *Manager) size(dir string) int64 {
	m.mu.Lock()
	size, known := m.sizes[dir]
	m.mu.Unlock()
	if known {
		return size
	}
	size = folderSize(dir)
	m.mu.Lock()
	m.sizes[dir] = size
	m.mu.Unlock()
	return size
}

// SetDefault keeps what games without a runner of their own start with. An empty ID leaves it to Default.
func (m *Manager) SetDefault(id string) error {
	if id != "" && Resolve(id, m.List()) == "" {
		return errors.New("this runner is not installed")
	}
	if err := atomicfile.WriteFileMkdir(m.defaultFile, []byte(id+"\n"), 0o600, 0o755); err != nil {
		return err
	}
	m.setChosen(id)
	m.changed()
	return nil
}

// TakeOver makes new the default runner when old was chosen as it.
func (m *Manager) TakeOver(old, new string) error {
	if m.chosenRunner() != old {
		return nil
	}
	return m.SetDefault(new)
}

// UpdateLatest starts the download of the newest build of a project, unless it is installed, and names it. It also
// returns the build the project's latest stood for until then, when it was downloaded here.
func (m *Manager) UpdateLatest(ctx context.Context, project string) (name, previous string, err error) {
	builds, err := m.Available(ctx)
	if err != nil {
		return "", "", err
	}
	i := slices.IndexFunc(builds, func(b Build) bool { return b.Newest && b.Project == project })
	if i < 0 {
		return "", "", errors.New("cannot find the newest " + project)
	}
	runners := m.List()
	if slices.ContainsFunc(runners, func(r Runner) bool { return r.Name == builds[i].Name }) {
		return "", "", nil
	}
	if old := Resolve(Latest(project), runners); old != "" && m.isOwn(old) {
		previous = old
	}
	return builds[i].Name, previous, m.Install(ctx, builds[i].Name, "")
}

// Chosen is the default runner as it was chosen, which may be the latest build of a project.
func (m *Manager) Chosen() string { return m.chosenRunner() }

// Newest is the build that updates a build downloaded here.
func (m *Manager) Newest(ctx context.Context, id string) (Build, error) {
	project := ProjectOf(filepath.Base(id))
	if !m.isOwn(id) || project == "" {
		return Build{}, errors.New("only builds downloaded here can be updated")
	}
	builds, err := m.Available(ctx)
	if err != nil {
		return Build{}, err
	}
	i := slices.IndexFunc(builds, func(b Build) bool { return b.Newest && b.Project == project })
	switch {
	case i < 0:
		return Build{}, errors.New("cannot find the newest " + project)
	case builds[i].Name == filepath.Base(id):
		return Build{}, errors.New(builds[i].Name + " is the newest")
	}
	return builds[i], nil
}

func (m *Manager) Available(ctx context.Context) ([]Build, error) {
	m.mu.Lock()
	builds, fresh := m.builds, time.Since(m.fetched) < releasesFresh
	m.mu.Unlock()
	if fresh {
		return builds, nil
	}
	builds, err := fetchBuilds(ctx, m.Client, m.api)
	if err != nil {
		return nil, err
	}
	m.mu.Lock()
	m.builds, m.fetched = builds, time.Now()
	m.mu.Unlock()
	return builds, nil
}

func (m *Manager) Remove(id string) error {
	if !m.isOwn(id) || !isProton(id) {
		return errors.New("only builds downloaded here can be removed")
	}
	m.mu.Lock()
	busy := m.find(filepath.Base(id)) != nil
	m.mu.Unlock()
	if busy {
		return errors.New("it is still being set up")
	}
	// Out of the way in one step, so that a half deleted build never looks like a whole one.
	doomed := filepath.Join(filepath.Dir(id), temporaryMark+filepath.Base(id)+".old")
	if err := os.RemoveAll(doomed); err != nil {
		return err
	}
	if err := os.Rename(id, doomed); err != nil {
		return err
	}
	m.mu.Lock()
	delete(m.sizes, id)
	m.mu.Unlock()
	m.changed()
	return os.RemoveAll(doomed)
}

// Clean removes what an install left behind when the app was killed. The folders can hold other things too.
func (m *Manager) Clean() {
	for _, dir := range append(m.own(), m.folder()) {
		entries, _ := os.ReadDir(dir)
		for _, entry := range entries {
			if strings.HasPrefix(entry.Name(), temporaryMark) {
				_ = os.RemoveAll(filepath.Join(dir, entry.Name()))
			}
		}
	}
}

// runSetup starts nothing but "true" in the container of the build, for which umu downloads the container.
func runSetup(ctx context.Context, umu, proton string) error {
	ctx, cancel := context.WithTimeout(ctx, setupLimit)
	defer cancel()
	// umu makes a prefix even when it has no use for one.
	prefix, err := os.MkdirTemp("", "dgames-setup-")
	if err != nil {
		return err
	}
	defer func() { _ = os.RemoveAll(prefix) }()
	cmd := exec.CommandContext(ctx, umu, "/usr/bin/true")
	cmd.Env = append(os.Environ(), "PROTONPATH="+proton, "GAMEID="+defaultFixes, "UMU_NO_PROTON=1", "WINEPREFIX="+prefix)
	cmd.WaitDelay = setupGrace
	out, err := cmd.CombinedOutput()
	if err != nil {
		lines := strings.Split(strings.TrimSpace(string(out)), "\n")
		return fmt.Errorf("cannot set up the Steam runtime: %s", cmp.Or(lines[len(lines)-1], err.Error()))
	}
	return nil
}
