package launchers

import (
	"cmp"
	"errors"
	"fmt"
	"hash/crc32"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/allanabiud/dux-games/core/internal/library"
	"github.com/duxlabs-dev/dux-go/atomicfile"
)

const (
	// PlayCommand starts a game of the library and stays until it ended. Steam runs it for the games added there.
	PlayCommand      = "play"
	shortcutsBackup  = ".dux-games-backup"
	steamCloseLimit  = 40 * time.Second
	steamCloseChecks = 500 * time.Millisecond
)

var (
	ErrSteamOpen    = errors.New("Steam has to be closed first") //nolint:staticcheck // a name
	errNoAccount    = errors.New("log in to Steam once first")
	errSteamPlaying = errors.New("a game is running in Steam")
	errSteamStays   = errors.New("Steam did not close") //nolint:staticcheck // a name

	playOptions   = regexp.MustCompile(`^` + PlayCommand + ` ([0-9a-f]+)$`)
	steamGameRuns = regexp.MustCompile(`SteamLaunch AppId=[0-9]`)
	// SteamOpen can be replaced by tests, which should not depend on the Steam of whoever runs them.
	SteamOpen = func() bool { return len(processesOf("steam")) > 0 }
)

// shortcutsPath is the list of games that were added to Steam by hand, of the account that was used last. The Steam from
// Flathub cannot start programs outside of it.
func shortcutsPath() (string, bool) {
	for _, s := range steamInstalls() {
		if s.command[0] != "steam" {
			continue
		}
		configs, _ := filepath.Glob(filepath.Join(s.root, "userdata/*/config/localconfig.vdf"))
		latest, at := "", time.Time{}
		for _, path := range configs {
			account := filepath.Base(filepath.Dir(filepath.Dir(path)))
			info, err := os.Stat(path)
			if err == nil && steamID.MatchString(account) && account != "0" && info.ModTime().After(at) {
				latest, at = path, info.ModTime()
			}
		}
		return filepath.Join(filepath.Dir(latest), "shortcuts.vdf"), latest != ""
	}
	return "", false
}

// HasSteam tells whether games can be added to Steam here.
func HasSteam() bool {
	return slices.ContainsFunc(steamInstalls(), func(s steam) bool { return s.command[0] == "steam" })
}

// SteamEntry is how Steam lists one of our games.
type SteamEntry struct {
	name    string
	program string
	number  uint32
	grid    string
}

// InSteam has our games that Steam lists, by their IDs.
func InSteam() map[string]SteamEntry {
	entries := map[string]SteamEntry{}
	path, ok := shortcutsPath()
	if !ok {
		return entries
	}
	_, list, err := readShortcuts(path)
	if err != nil {
		return entries
	}
	grid := filepath.Join(filepath.Dir(path), "grid")
	for _, entry := range list.block {
		if id := ourGame(entry.block); id != "" {
			entries[id] = SteamEntry{name: entry.block.text("AppName"), program: strings.Trim(entry.block.text("Exe"), `"`), number: entry.block.number("appid"), grid: grid}
		}
	}
	return entries
}

// Outdated tells whether the name, the artwork or the program that starts it changed since the game was added, such
// as after the app was installed elsewhere. The pictures are told apart by their size, which needs no reading.
func (e SteamEntry) Outdated(game library.Game, program string) bool {
	if e.name != game.Name || e.program != program {
		return true
	}
	for kind, path := range steamArt(game) {
		names := steamPictures[kind]
		want, _ := os.Stat(path)
		for _, name := range names {
			base := filepath.Join(e.grid, strconv.FormatUint(uint64(e.number), 10)+name)
			png, _ := os.Stat(base + ".png")
			jpg, _ := os.Stat(base + ".jpg")
			have := cmp.Or(png, jpg)
			switch {
			case want == nil && have == nil:
			case want == nil, have == nil, want.Size() != have.Size():
				return true
			}
		}
	}
	return false
}

// steamArt has every type Steam takes, empty where the game has none.
func steamArt(game library.Game) map[string]string {
	art := map[string]string{}
	for kind := range steamPictures {
		art[kind] = game.Art[kind]
	}
	art["icon"] = cmp.Or(art["icon"], game.Icon)
	return art
}

func ourGame(shortcut binaryVDF) string {
	match := playOptions.FindStringSubmatch(shortcut.text("LaunchOptions"))
	if match == nil || !strings.Contains(filepath.Base(strings.Trim(shortcut.text("Exe"), `"`)), "dgames") {
		return ""
	}
	return match[1]
}

func readShortcuts(path string) (binaryVDF, *binaryEntry, error) {
	file := binaryVDF{{kind: binaryBlock, key: "shortcuts"}}
	data, err := os.ReadFile(path)
	if err == nil && len(data) > 0 {
		file, err = parseBinaryVDF(data)
	}
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, nil, fmt.Errorf("cannot read the games added to Steam: %w", err)
	}
	list := file.find("shortcuts")
	if list == nil || list.kind != binaryBlock {
		return nil, nil, fmt.Errorf("cannot read the games added to Steam: %w", errVDF)
	}
	return file, list, nil
}

// AddToSteam lists a game in Steam, which starts the program with the ID of the game.
func AddToSteam(game library.Game, program string) error {
	return changeShortcuts(func(list *binaryEntry, grid string) error {
		list.block = slices.DeleteFunc(list.block, func(e binaryEntry) bool { return ourGame(e.block) == game.ID })
		// The same number each time, by which Steam remembers its settings for the game.
		number := crc32.ChecksumIEEE([]byte("dgames "+game.ID)) | 1<<31
		icon, err := putArtwork(grid, number, steamArt(game))
		if err != nil {
			return err
		}
		list.block = append(list.block, binaryEntry{kind: binaryBlock, block: binaryVDF{
			numberEntry("appid", number),
			textEntry("AppName", game.Name),
			textEntry("Exe", `"`+program+`"`),
			textEntry("StartDir", `"`+filepath.Dir(program)+`"`),
			textEntry("icon", icon),
			textEntry("ShortcutPath", ""),
			textEntry("LaunchOptions", PlayCommand+" "+game.ID),
			numberEntry("IsHidden", 0),
			numberEntry("AllowDesktopConfig", 1),
			numberEntry("AllowOverlay", 1),
			numberEntry("OpenVR", 0),
			numberEntry("Devkit", 0),
			textEntry("DevkitGameID", ""),
			numberEntry("DevkitOverrideAppID", 0),
			numberEntry("LastPlayTime", 0),
			textEntry("FlatpakAppID", ""),
			{kind: binaryBlock, key: "tags"},
		}})
		return nil
	})
}

func RemoveFromSteam(id string) error {
	return changeShortcuts(func(list *binaryEntry, grid string) error {
		list.block = slices.DeleteFunc(list.block, func(e binaryEntry) bool {
			if ourGame(e.block) != id {
				return false
			}
			clearArtwork(grid, e.block.number("appid"))
			return true
		})
		return nil
	})
}

// changeShortcuts keeps a copy of how the list was. An open Steam would write its own list over the change.
func changeShortcuts(change func(list *binaryEntry, grid string) error) error {
	path, ok := shortcutsPath()
	if !ok {
		return errNoAccount
	}
	if SteamOpen() {
		return ErrSteamOpen
	}
	file, list, err := readShortcuts(path)
	if err != nil {
		return err
	}
	before := file.encode()
	if err := change(list, filepath.Join(filepath.Dir(path), "grid")); err != nil {
		return err
	}
	for i := range list.block {
		list.block[i].key = strconv.Itoa(i)
	}
	if isFile(path) {
		if err := atomicfile.WriteFile(path+shortcutsBackup, before, 0o600); err != nil {
			return err
		}
	}
	return atomicfile.WriteFile(path, file.encode(), 0o600)
}

// steamPictures are the names Steam looks for, after the number of the game. The one without anything is for its
// wide tiles.
var steamPictures = map[string][]string{"grid": {"p"}, "hero": {"_hero", ""}, "logo": {"_logo"}, "icon": {"_icon"}}

func putArtwork(grid string, number uint32, art map[string]string) (icon string, err error) {
	clearArtwork(grid, number)
	for kind, names := range steamPictures {
		data, err := os.ReadFile(art[kind])
		if art[kind] == "" || errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return "", err
		}
		// Steam only looks for these two, and recognises the picture by its content.
		ext := ".png"
		if filepath.Ext(art[kind]) == ".jpg" {
			ext = ".jpg"
		}
		for _, name := range names {
			path := filepath.Join(grid, strconv.FormatUint(uint64(number), 10)+name+ext)
			if err := atomicfile.WriteFileMkdir(path, data, 0o644, 0o755); err != nil {
				return "", err
			}
			if kind == "icon" {
				icon = path
			}
		}
	}
	return icon, nil
}

func clearArtwork(grid string, number uint32) {
	for _, names := range steamPictures {
		for _, name := range names {
			for _, ext := range []string{".png", ".jpg"} {
				_ = os.Remove(filepath.Join(grid, strconv.FormatUint(uint64(number), 10)+name+ext))
			}
		}
	}
}

// WithSteamClosed closes Steam for the change and opens it again.
func WithSteamClosed(change func() error) error {
	if !SteamOpen() {
		return change()
	}
	if len(processesMatching(steamGameRuns)) > 0 {
		return errSteamPlaying
	}
	if err := exec.Command("steam", "-shutdown").Run(); err != nil {
		return fmt.Errorf("cannot close Steam: %w", err)
	}
	for begun := time.Now(); SteamOpen(); time.Sleep(steamCloseChecks) {
		if time.Since(begun) > steamCloseLimit {
			return errSteamStays
		}
	}
	err := change()
	again := exec.Command("steam")
	again.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if startErr := again.Start(); startErr == nil {
		go func() { _ = again.Wait() }()
	}
	return err
}

// processesOf leaves out what ended and only waits for its parent, which has no command line.
func processesOf(name string) []string {
	var found []string
	for _, dir := range processDirs() {
		comm, _ := os.ReadFile(filepath.Join(dir, "comm"))
		line, _ := os.ReadFile(filepath.Join(dir, "cmdline"))
		if strings.TrimSpace(string(comm)) == name && len(line) > 0 {
			found = append(found, dir)
		}
	}
	return found
}

func processesMatching(expression *regexp.Regexp) []string {
	var found []string
	for _, dir := range processDirs() {
		line, _ := os.ReadFile(filepath.Join(dir, "cmdline"))
		if expression.MatchString(strings.ReplaceAll(string(line), "\x00", " ")) {
			found = append(found, dir)
		}
	}
	return found
}

func processDirs() []string {
	dirs, _ := filepath.Glob("/proc/[0-9]*")
	return dirs
}
