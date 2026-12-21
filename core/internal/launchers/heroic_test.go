package launchers

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"testing"

	"github.com/allanabiud/dux-games/core/internal/library"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func cachedImage(t *testing.T, config, address string) string {
	t.Helper()
	sum := sha256.Sum256([]byte(address))
	return write(t, filepath.Join(config, "images-cache", hex.EncodeToString(sum[:])), "image")
}

func TestHeroicGames(t *testing.T) {
	home := newHome(t)
	config := filepath.Join(home, ".config/heroic")
	games := filepath.Join(home, "Games/Heroic")
	prefix := filepath.Join(games, "Prefixes/Shogun")
	require.NoError(t, os.MkdirAll(filepath.Join(prefix, "drive_c"), 0o755))

	// GOG, from Windows: started by the info file, with Heroic's prefix and settings.
	shogun := filepath.Join(games, "Shogun")
	write(t, filepath.Join(shogun, "Shogun.exe"), "")
	write(t, filepath.Join(shogun, "goggame-1.info"), `{"name": "Shogun", "playTasks": [
		{"type": "FileTask", "path": "Launcher.exe", "name": "Launcher"},
		{"type": "FileTask", "isPrimary": true, "path": "Shogun.exe", "arguments": "-fast", "name": "Shogun"}]}`)
	write(t, filepath.Join(config, "GamesConfig/1.json"), `{"1": {"winePrefix": "`+prefix+`", "wineVersion": {"name": "GE-Proton9-20", "type": "proton"},
		"enviromentOptions": [{"key": "DXVK_HUD", "value": "fps"}, {"key": "", "value": "x"}], "useGameMode": true, "showFps": true}, "version": "v0"}`)
	// GOG for Linux, by its start script, and Windows ones without a prefix yet or anything to start.
	write(t, filepath.Join(games, "Native/start.sh"), "")
	write(t, filepath.Join(games, "Fresh/Fresh.exe"), "")
	write(t, filepath.Join(games, "Fresh/goggame-3.info"), `{"playTasks": [{"type": "FileTask", "isPrimary": true, "path": "Fresh.exe"}]}`)
	write(t, filepath.Join(config, "GamesConfig/3.json"), `{"3": {"winePrefix": "`+filepath.Join(games, "Prefixes/missing")+`"}}`)
	require.NoError(t, os.MkdirAll(filepath.Join(games, "Odd"), 0o755))
	write(t, filepath.Join(config, "gog_store/installed.json"), `{"installed": [
		{"appName": "1", "platform": "windows", "executable": "", "install_path": "`+shogun+`"},
		{"appName": "2", "platform": "linux", "install_path": "`+filepath.Join(games, "Native")+`"},
		{"appName": "3", "platform": "windows", "install_path": "`+filepath.Join(games, "Fresh")+`"},
		{"appName": "4", "platform": "windows", "install_path": "`+filepath.Join(games, "Odd")+`"},
		{"appName": "5", "platform": "osx", "install_path": "`+shogun+`"},
		{"appName": "6", "platform": "windows", "install_path": "`+filepath.Join(games, "Gone")+`"},
		{"appName": "7", "platform": "windows", "install_path": "`+shogun+`", "is_dlc": true}]}`)
	write(t, filepath.Join(config, "store_cache/gog_library.json"), `{"games": [
		{"app_name": "1", "title": " Shogun Showdown ", "art_square": "https://img/tall.jpg", "art_cover": "https://img/wide.jpg", "art_logo": "https://img/missing.png"},
		{"app_name": "2", "title": "Native"}, {"app_name": "3", "title": "Fresh"}, {"app_name": "4", "title": "Odd"},
		{"app_name": "5", "title": "Mac"}, {"app_name": "6", "title": "Gone"}, {"app_name": "7", "title": "DLC"}]}`)
	tall := cachedImage(t, config, "https://img/tall.jpg")
	wide := cachedImage(t, config, "https://img/wide.jpg")
	icon := write(t, filepath.Join(config, "icons/1.png"), "icon")
	write(t, filepath.Join(config, "store/timestamp.json"), `{"1": {"lastPlayed": "2026-12-21T21:43:32.399Z", "totalPlayed": 90}, "8": {"totalPlayed": "broken"}}`)

	// Epic and Amazon start through Heroic, and games added by hand directly.
	require.NoError(t, os.MkdirAll(filepath.Join(games, "Epic"), 0o755))
	write(t, filepath.Join(config, "legendaryConfig/legendary/installed.json"), `{"Fortune": {"title": "Fortune", "platform": "Windows", "install_path": "`+filepath.Join(games, "Epic")+`", "executable": "Bin\\Game.exe"}}`)
	require.NoError(t, os.MkdirAll(filepath.Join(games, "Amazon"), 0o755))
	write(t, filepath.Join(config, "nile_config/nile/installed.json"), `[{"id": "amzn1.game", "path": "`+filepath.Join(games, "Amazon")+`"}]`)
	write(t, filepath.Join(config, "nile_config/nile/library.json"), `[{"product": {"id": "amzn1.game", "title": "Prime"}}]`)
	own := write(t, filepath.Join(home, "Own/run.sh"), "")
	write(t, filepath.Join(config, "sideload_apps/library.json"), `{"games": [
		{"app_name": "own", "title": "Own", "install": {"executable": "`+own+`", "platform": "linux"}, "art_square": "`+icon+`"},
		{"app_name": "removed", "title": "Removed", "is_installed": false, "install": {"executable": "`+own+`", "platform": "linux"}},
		{"app_name": "web", "title": "Web", "install": {"executable": "`+own+`", "platform": "Browser"}}]}`)

	sources := Sources()
	require.Len(t, sources, 1)
	assert.Equal(t, Source{Kind: Heroic, Path: config, Games: []library.Game{
		{Name: "Fortune", Launcher: "heroic:legendary:Fortune", Platform: library.Windows, Art: map[string]string{}},
		{Name: "Fresh", Exec: filepath.Join(games, "Fresh/Fresh.exe"), Dir: filepath.Join(games, "Fresh"), Platform: library.Windows, Art: map[string]string{}},
		{Name: "Native", Exec: filepath.Join(games, "Native/start.sh"), Dir: filepath.Join(games, "Native"), Art: map[string]string{}},
		{Name: "Odd", Launcher: "heroic:gog:4", Platform: library.Windows, Art: map[string]string{}},
		{Name: "Own", Exec: own, Dir: filepath.Dir(own), Art: map[string]string{"grid": icon}},
		{Name: "Prime", Launcher: "heroic:nile:amzn1.game", Platform: library.Windows, Art: map[string]string{}},
		{
			Name: "Shogun Showdown", Exec: filepath.Join(shogun, "Shogun.exe"), Args: "-fast", Dir: shogun, Platform: library.Windows,
			Prefix: prefix, Runner: "GE-Proton9-20", Env: map[string]string{"DXVK_HUD": "fps"}, Tools: []string{library.GameMode, library.MangoHud},
			Icon: icon, Art: map[string]string{"grid": tall, "hero": wide, "icon": icon}, Playtime: 5400, LastPlayed: 1797889412,
		},
	}}, sources[0])
}

func TestHeroicStarts(t *testing.T) {
	home := newHome(t)
	config := filepath.Join(home, ".var/app/com.heroicgameslauncher.hgl/config/heroic")
	dir := filepath.Join(home, "Games/Epic (1)")
	require.NoError(t, os.MkdirAll(dir, 0o755))
	write(t, filepath.Join(config, "legendaryConfig/legendary/installed.json"), `{"Fortune": {"title": "Fortune", "platform": "Windows", "install_path": "`+dir+`/"}}`)
	t.Setenv("PATH", filepath.Join(home, "bin"))
	_, err := Through("heroic:legendary:Fortune")
	require.ErrorContains(t, err, "install Heroic")
	write(t, filepath.Join(home, "bin/flatpak"), "#!/bin/sh\n")

	start, err := Through("heroic:legendary:Fortune")
	require.NoError(t, err)
	assert.Equal(t, []string{"flatpak", "run", "com.heroicgameslauncher.hgl", "heroic://launch?appName=Fortune&gui=false&runner=legendary"}, start.Command)
	assert.Regexp(t, start.Process, "wine "+dir+"/Bin/Game.exe")
	assert.NotRegexp(t, start.Process, "wine "+dir+"x/Game.exe")
	for _, gone := range []string{"heroic:legendary:Other", "heroic:gog:Fortune", "heroic:zoom:Fortune", "heroic:legendary"} {
		_, err = Through(gone)
		require.ErrorIs(t, err, errGone, gone)
	}
}
