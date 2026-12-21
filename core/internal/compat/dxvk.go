package compat

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"time"

	"github.com/allanabiud/dux-games/core/internal/library"
	"github.com/duxlabs-dev/dux-go/atomicfile"
)

// DXVK draws Direct3D 8 to 11 through Vulkan, which Wine itself does through OpenGL. Proton comes with it already.
const (
	dxvkVersion = "3.2.1"
	dxvkSize    = 18671440
	dxvkSum     = "18798917339c189a6b310f7f72a52fb85bbffc3b2c947b7934b5d271e522405c"
	// dxvkLimit is longer than a game waits for it, since the user asked for it and sees how it goes.
	dxvkLimit   = 10 * time.Minute
	dxvkAddress = "https://github.com/doitsujin/dxvk/releases/download/v" + dxvkVersion + "/dxvk-" + dxvkVersion + ".tar.gz"
)

var dxvkDlls = []string{"d3d8", "d3d9", "d3d10core", "d3d11", "dxgi"}

// UsesDXVK is true for games on Wine where Vulkan works, unless the game was set not to.
func (f *Finder) UsesDXVK(g library.Game) bool {
	return IsWine(f.runnerOf(g)) && f.hasVulkan() && !g.NoDXVK
}

// addDXVK puts its libraries in the prefix, and has the game take them over Wine's own. The game's own choices for
// them still count.
func (f *Finder) addDXVK(g library.Game, launch *Launch) error {
	windows := filepath.Join(g.Prefix, "drive_c/windows")
	// A 32-bit prefix has no second folder, and its first one takes the 32-bit libraries.
	folders := map[string]string{"x64": "system32", "x32": "syswow64"}
	if isDir(filepath.Join(windows, "system32")) && !isDir(filepath.Join(windows, "syswow64")) || g.Env["WINEARCH"] == "win32" {
		folders = map[string]string{"x32": "system32"}
	}
	for from, to := range folders {
		for _, name := range dxvkDlls {
			if err := copyIfChanged(filepath.Join(f.ownDXVK, from, name+".dll"), filepath.Join(windows, to, name+".dll")); err != nil {
				return fmt.Errorf("cannot add DXVK to the prefix: %w", err)
			}
		}
	}
	overrides := ""
	for _, name := range dxvkDlls {
		overrides += name + ","
	}
	launch.Env["WINEDLLOVERRIDES"] = overrides[:len(overrides)-1] + "=n,b;" + launch.Env["WINEDLLOVERRIDES"]
	return nil
}

// copyIfChanged leaves a file that is already the same, which is the case at every start but the first.
func copyIfChanged(from, to string) error {
	data, err := os.ReadFile(from)
	if err != nil {
		return err
	}
	if old, err := os.ReadFile(to); err == nil && bytes.Equal(old, data) {
		return nil
	}
	return atomicfile.WriteFileMkdir(to, data, 0o644, 0o755)
}

// DXVKState is what the settings show about DXVK. Progress is -1 when it is not being downloaded.
type DXVKState struct {
	Usable     bool    `json:"usable"`
	Downloaded bool    `json:"downloaded"`
	Version    string  `json:"version"`
	Size       int64   `json:"size"`
	Progress   float64 `json:"progress"`
}

// dxvkState needs the runners, which State has already listed.
func (m *Manager) dxvkState(runners []Runner) DXVKState {
	state := DXVKState{
		Usable:     m.hasVulkan() && slices.ContainsFunc(runners, func(r Runner) bool { return IsWine(r.ID) }),
		Downloaded: isDir(m.ownDXVK),
		Version:    dxvkVersion,
		Progress:   m.dxvkProgress(),
	}
	if state.Downloaded {
		state.Size = folderSize(filepath.Dir(m.ownDXVK))
	}
	return state
}

func (m *Manager) dxvkProgress() float64 {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.dxvkDone
}

// setDXVKProgress only tells the UI about whole percents.
func (m *Manager) setDXVKProgress(done float64) {
	m.mu.Lock()
	changed := done < 0 || m.dxvkDone < 0 || int(done*100) != int(m.dxvkDone*100)
	m.dxvkDone = done
	m.mu.Unlock()
	if changed {
		m.changed()
	}
}

// GetDXVK downloads DXVK before a game needs it.
func (m *Manager) GetDXVK(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, dxvkLimit)
	defer cancel()
	return m.needDXVK(ctx)
}

// RemoveDXVK leaves the copies in the prefixes. A game that uses it gets it again when it starts.
func (m *Manager) RemoveDXVK() error {
	if m.dxvkProgress() >= 0 {
		return errors.New("DXVK is being downloaded")
	}
	err := os.RemoveAll(filepath.Dir(m.ownDXVK))
	m.changed()
	return err
}

// needDXVK downloads DXVK the first time a game uses it.
func (m *Manager) needDXVK(ctx context.Context) error {
	release, err := m.hold(ctx)
	if err != nil {
		return err
	}
	defer release()
	if isDir(m.ownDXVK) {
		return nil
	}
	m.setDXVKProgress(0)
	defer m.setDXVKProgress(-1)
	part := m.partFile("dxvk")
	size := m.dxvkSource.Size
	progress := func(done int64) { m.setDXVKProgress(float64(done) / float64(size)) }
	if err := download(ctx, m.Client, m.dxvkSource.url, m.dxvkSource.sha256, part, size, progress); err != nil {
		return err
	}
	if err := unpackFile(ctx, part, gzipTar, filepath.Dir(m.ownDXVK)); err != nil {
		return err
	}
	_ = os.Remove(part)
	if !isDir(m.ownDXVK) {
		return errors.New("the DXVK download has other files than expected")
	}
	return nil
}

func isDir(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}
