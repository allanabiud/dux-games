// Package compat finds what can run Windows games on this system, and works out how each of them is called.
package compat

import (
	"cmp"
	"errors"
	"fmt"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/allanabiud/dux-games/core/internal/library"
	"github.com/duxlabs-dev/dux-go/log"
)

const (
	Wine         = "wine"
	umuCommand   = "umu-run"
	noMenuFiles  = "winemenubuilder.exe=d"
	protonUser   = "steamuser"
	defaultFixes = "umu-default"
)

var (
	ErrNoRunner = errors.New("get a Proton build in the settings, or install Wine, to play Windows games")
	ErrNoUmu    = errors.New("download a Proton build in the settings, which also gets what starts it")
)

// Runner is Wine or one Proton build. The ID of a Proton build is its folder.
type Runner struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// Launch is what goes in front of the game's executable, and the variables it needs.
type Launch struct {
	Command []string
	Runner  string
	// New is set when the prefix has yet to be filled, which takes a while.
	New bool
	Env map[string]string
}

type Finder struct {
	// ownDirs is where builds were downloaded to, and protonDirs where other apps have them. Each holds one folder
	// for each build.
	ownDirs    []string
	protonDirs []string
	hasVulkan  func() bool
	// wineDirs is where other apps keep builds of Wine.
	wineDirs []string
	// ownUmu is the copy the app downloads for systems without umu.
	ownUmu string
	// ownDXVK is the folder of the DXVK release the app downloads, with one folder for 32 and one for 64 bits.
	ownDXVK string

	mu     sync.Mutex
	chosen string
}

func NewFinder(dataDir string) *Finder {
	home, _ := os.UserHomeDir()
	share := cmp.Or(os.Getenv("XDG_DATA_HOME"), filepath.Join(home, ".local/share"))
	config := cmp.Or(os.Getenv("XDG_CONFIG_HOME"), filepath.Join(home, ".config"))
	flatpak := filepath.Join(home, ".var/app")
	return &Finder{
		ownDirs: []string{filepath.Join(dataDir, "runners")},
		protonDirs: []string{
			filepath.Join(share, "Steam/compatibilitytools.d"),
			filepath.Join(share, "Steam/steamapps/common"),
			filepath.Join(home, ".steam/root/compatibilitytools.d"),
			filepath.Join(home, ".steam/root/steamapps/common"),
			filepath.Join(share, "umu/compatibilitytools"),
			"/usr/share/steam/compatibilitytools.d",
			filepath.Join(flatpak, "com.valvesoftware.Steam/.local/share/Steam/compatibilitytools.d"),
			filepath.Join(share, "lutris/runners/proton"),
			filepath.Join(config, "heroic/tools/proton"),
			filepath.Join(flatpak, "com.heroicgameslauncher.hgl/config/heroic/tools/proton"),
		},
		wineDirs: []string{
			filepath.Join(share, "lutris/runners/wine"),
			filepath.Join(flatpak, "net.lutris.Lutris/data/lutris/runners/wine"),
			filepath.Join(config, "heroic/tools/wine"),
			filepath.Join(flatpak, "com.heroicgameslauncher.hgl/config/heroic/tools/wine"),
		},
		hasVulkan: vulkanCheck(),
	}
}

// List has the newest Proton builds first, then the builds of Wine, and the system's Wine last.
func (f *Finder) List() []Runner {
	seen := map[string]bool{}
	runners := builds(slices.Concat(f.own(), f.protonDirs), isProton, seen)
	runners = append(runners, builds(f.wineDirs, isWineBuild, seen)...)
	if _, err := exec.LookPath(Wine); err == nil {
		runners = append(runners, Runner{ID: Wine, Name: "Wine"})
	}
	return runners
}

func (f *Finder) own() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.ownDirs)
}

func (f *Finder) setChosen(id string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.chosen = id
}

func (f *Finder) chosenRunner() string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.chosen
}

// builds has one runner for each folder in dirs that is one, the newest first.
func builds(dirs []string, is func(string) bool, seen map[string]bool) []Runner {
	runners := []Runner{}
	for _, dir := range dirs {
		entries, _ := os.ReadDir(dir)
		for _, entry := range entries {
			path := filepath.Join(dir, entry.Name())
			real, err := filepath.EvalSymlinks(path)
			if err != nil || strings.HasPrefix(entry.Name(), ".") || seen[real] || !is(path) {
				continue
			}
			seen[real] = true
			runners = append(runners, Runner{ID: path, Name: entry.Name()})
		}
	}
	slices.SortStableFunc(runners, func(a, b Runner) int { return compareNatural(b.Name, a.Name) })
	return runners
}

// Default is what a game without a runner of its own gets.
func (f *Finder) Default(runners []Runner) string {
	return Resolve(f.DefaultChoice(runners), runners)
}

// DefaultChoice is the default as it was chosen, which may follow a project's newest build.
func (f *Finder) DefaultChoice(runners []Runner) string {
	if chosen := f.chosenRunner(); Resolve(chosen, runners) != "" {
		return chosen
	}
	return f.automatic(runners)
}

// RunnerOf is the build a game starts with.
func (f *Finder) RunnerOf(g library.Game, runners []Runner) string {
	if g.Runner == "" {
		return f.Default(runners)
	}
	if id := Resolve(g.Runner, runners); id != "" {
		return id
	}
	if IsLatest(g.Runner) {
		return f.Default(runners)
	}
	return g.Runner
}

// latestOf names the choice that follows a project's newest build.
const latestOf = "latest:"

// Latest is the choice of the newest installed build of a project, whichever it is when the game starts.
func Latest(project string) string { return latestOf + project }

func IsLatest(id string) bool { return strings.HasPrefix(id, latestOf) }

// LatestProject is the project a choice of the newest is for, or empty for any other runner.
func LatestProject(id string) string {
	if !IsLatest(id) {
		return ""
	}
	return strings.TrimPrefix(id, latestOf)
}

// Resolve is the installed build a choice stands for, or empty when there is none. A build that is gone gives way
// to the newest of its project, so a game keeps starting when another launcher replaced it.
func Resolve(id string, runners []Runner) string {
	project := strings.TrimPrefix(id, latestOf)
	if !IsLatest(id) {
		if slices.ContainsFunc(runners, func(r Runner) bool { return r.ID == id }) {
			return id
		}
		project = ProjectOf(filepath.Base(id))
	}
	if project == "" {
		return ""
	}
	// The list has the newest first.
	if i := slices.IndexFunc(runners, func(r Runner) bool { return ProjectOf(r.Name) == project }); i >= 0 {
		return runners[i].ID
	}
	return ""
}

func (f *Finder) HasVulkan() bool { return f.hasVulkan() }

// SetVulkan replaces the check, for tests that should not depend on the computer they run on.
func (f *Finder) SetVulkan(has bool) { f.hasVulkan = func() bool { return has } }

func (f *Finder) umu() (string, error) {
	if path, err := exec.LookPath(umuCommand); err == nil {
		return path, nil
	}
	if info, err := os.Stat(f.ownUmu); err != nil || !info.Mode().IsRegular() {
		return "", ErrNoUmu
	}
	if _, err := exec.LookPath("python3"); err != nil {
		return "", ErrNoPython
	}
	return f.ownUmu, nil
}

// UmuFrom tells where umu comes from: the system, the app's own download, or nowhere yet.
func (f *Finder) UmuFrom() string {
	if _, err := exec.LookPath(umuCommand); err == nil {
		return "system"
	}
	if info, err := os.Stat(f.ownUmu); err == nil && info.Mode().IsRegular() {
		return "app"
	}
	return ""
}

// automatic is GE-Proton where Vulkan works, otherwise Wine, which draws through OpenGL.
func (f *Finder) automatic(runners []Runner) string {
	hasWine := slices.ContainsFunc(runners, func(r Runner) bool { return r.ID == Wine })
	_, noUmu := f.umu()
	switch {
	case len(runners) == 0:
		return ""
	case hasWine && (noUmu != nil || !f.hasVulkan()):
		return Wine
	}
	pick := runners[0]
	if i := slices.IndexFunc(runners, func(r Runner) bool { return strings.HasPrefix(r.Name, "GE-Proton") }); i >= 0 {
		pick = runners[i]
	}
	// A build of a known project is followed to its newer ones.
	if project := ProjectOf(pick.Name); project != "" {
		return Latest(project)
	}
	return pick.ID
}

// Prepare makes the prefix if it is new. The runner itself fills it when the game starts.
func (f *Finder) Prepare(g library.Game) (Launch, error) {
	id := f.runnerOf(g)
	if id == "" {
		return Launch{}, ErrNoRunner
	}
	launch := Launch{Runner: id, New: !IsPrefix(g.Prefix), Env: map[string]string{"WINEPREFIX": g.Prefix}}
	if !launch.New {
		if err := shareProfile(g.Prefix, !IsWine(id)); err != nil {
			log.Warnf("cannot share the Windows profile of %s: %v", g.Prefix, err)
		}
	}
	switch {
	case IsWine(id):
		wine, err := wineOf(id)
		if err != nil {
			return Launch{}, err
		}
		launch.Command = []string{wine}
		launch.Env["WINEDEBUG"] = cmp.Or(os.Getenv("WINEDEBUG"), "fixme-all")
		// winetricks and the like find the same Wine through these.
		launch.Env["WINE"] = wine
		if id != Wine {
			launch.Env["WINESERVER"] = filepath.Join(id, "bin/wineserver")
		}
	case !isProton(id):
		return Launch{}, fmt.Errorf("%s is gone, choose another runner for the game", filepath.Base(id))
	default:
		umu, err := f.umu()
		if err != nil {
			return Launch{}, err
		}
		launch.Command = []string{umu}
		launch.Env["PROTONPATH"] = id
		launch.Env["GAMEID"] = defaultFixes
		// umu would hold the game back to update its runtime, which comes with the next Proton download instead.
		launch.Env["UMU_RUNTIME_UPDATE"] = "0"
		if !f.hasVulkan() {
			launch.Env["PROTON_USE_WINED3D"] = "1"
		}
	}
	for key, value := range g.Env {
		launch.Env[key] = value
	}
	// Without this, installers and some games leave entries in the desktop's own menu.
	overrides := []string{cmp.Or(launch.Env["WINEDLLOVERRIDES"], os.Getenv("WINEDLLOVERRIDES"))}
	for _, name := range slices.Sorted(maps.Keys(g.Dlls)) {
		overrides = append(overrides, name+"="+g.Dlls[name])
	}
	launch.Env["WINEDLLOVERRIDES"] = strings.TrimPrefix(strings.Join(append(overrides, noMenuFiles), ";"), ";")
	return launch, makePrefix(g.Prefix)
}

// makePrefix finds out early whether the drive can hold a prefix, since Wine only fails with a long log.
func makePrefix(dir string) error {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("cannot make the prefix: %w", err)
	}
	probe := filepath.Join(dir, ".link:test")
	_ = os.Remove(probe)
	if err := os.Symlink("..", probe); err != nil {
		return fmt.Errorf("%s cannot hold a prefix, it has to be on a Linux file system you can write to", dir)
	}
	return os.Remove(probe)
}

// shareProfile lets Proton and Wine use one Windows profile, since Proton names it steamuser and Wine after the user.
// The missing one becomes a link to the other; nothing that is there is changed.
func shareProfile(prefix string, proton bool) error {
	mine := cmp.Or(os.Getenv("USER"), "user")
	want, other := mine, protonUser
	if proton {
		want, other = protonUser, mine
	}
	users := filepath.Join(prefix, "drive_c", "users")
	if want == other {
		return nil
	}
	if _, err := os.Lstat(filepath.Join(users, want)); !errors.Is(err, os.ErrNotExist) {
		return nil
	}
	info, err := os.Lstat(filepath.Join(users, other))
	if err != nil || !info.IsDir() {
		return nil
	}
	return os.Symlink(other, filepath.Join(users, want))
}

// IsPrefix is false until the runner has filled the folder.
func IsPrefix(dir string) bool {
	_, err := os.Stat(filepath.Join(dir, "system.reg"))
	return err == nil
}

// IsWine is true for the system's Wine and builds of it, which start games without umu.
func IsWine(id string) bool { return id == Wine || isWineBuild(id) }

func wineOf(id string) (string, error) {
	if id != Wine {
		return filepath.Join(id, "bin", Wine), nil
	}
	wine, err := exec.LookPath(Wine)
	if err != nil {
		return "", ErrNoRunner
	}
	return wine, nil
}

func isWineBuild(dir string) bool {
	info, err := os.Stat(filepath.Join(dir, "bin", Wine))
	return filepath.IsAbs(dir) && err == nil && info.Mode().IsRegular() && info.Mode()&0o111 != 0 && !isProton(dir)
}

func isProton(dir string) bool {
	for _, name := range []string{"proton", "toolmanifest.vdf"} {
		if info, err := os.Stat(filepath.Join(dir, name)); err != nil || !info.Mode().IsRegular() {
			return false
		}
	}
	return true
}

// compareNatural puts GE-Proton9-27 before GE-Proton11-1.
func compareNatural(a, b string) int {
	for a != "" && b != "" {
		partA, partB := leadingPart(a), leadingPart(b)
		a, b = a[len(partA):], b[len(partB):]
		numA, errA := strconv.Atoi(partA)
		numB, errB := strconv.Atoi(partB)
		order := strings.Compare(partA, partB)
		if errA == nil && errB == nil {
			order = cmp.Compare(numA, numB)
		}
		if order != 0 {
			return order
		}
	}
	return cmp.Compare(len(a), len(b))
}

// leadingPart is the run of digits, or of anything else, that s starts with.
func leadingPart(s string) string {
	isDigit := func(c byte) bool { return c >= '0' && c <= '9' }
	end := 1
	for end < len(s) && isDigit(s[end]) == isDigit(s[0]) {
		end++
	}
	return s[:end]
}
