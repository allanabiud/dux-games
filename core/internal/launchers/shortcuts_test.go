package launchers

import (
	"maps"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/allanabiud/dux-games/core/internal/library"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func setSteamOpen(t *testing.T, open bool) {
	t.Helper()
	before := SteamOpen
	SteamOpen = func() bool { return open }
	t.Cleanup(func() { SteamOpen = before })
}

func newAccount(t *testing.T, home string) string {
	t.Helper()
	config := filepath.Join(home, ".local/share/Steam/userdata/12/config")
	require.NoError(t, os.MkdirAll(filepath.Join(home, ".local/share/Steam/steamapps"), 0o755))
	write(t, filepath.Join(config, "localconfig.vdf"), "")
	return config
}

func TestAddToSteam(t *testing.T) {
	home := newHome(t)
	setSteamOpen(t, false)
	assert.False(t, HasSteam())
	config := newAccount(t, home)
	assert.True(t, HasSteam())
	list := filepath.Join(config, "shortcuts.vdf")

	// One that another program added, with a value and an order we don't use.
	theirs := binaryVDF{{kind: binaryBlock, key: "shortcuts", block: binaryVDF{{kind: binaryBlock, key: "0", block: binaryVDF{
		textEntry("exe", `"/usr/bin/other"`), textEntry("LaunchOptions", "play ab12"), {kind: binaryLong, key: "Odd", raw: []byte("12345678")}, numberEntry("appid", 7),
	}}}}}
	write(t, list, string(theirs.encode()))
	cover := write(t, filepath.Join(home, "a.jpg"), "cover")
	hero := write(t, filepath.Join(home, "b.webp"), "hero")
	icon := write(t, filepath.Join(home, "c.png"), "icon")
	game := library.Game{ID: "ab12", Name: "Émile", Icon: icon, Art: map[string]string{"grid": cover, "hero": hero, "logo": "/gone.png"}}

	assert.Empty(t, InSteam())
	program := "/opt/my apps/dgames"
	require.NoError(t, AddToSteam(game, program))
	assert.Equal(t, []string{"ab12"}, slices.Collect(maps.Keys(InSteam())))
	assert.False(t, InSteam()["ab12"].Outdated(game, program))
	backup, err := os.ReadFile(list + shortcutsBackup)
	require.NoError(t, err)
	assert.Equal(t, theirs.encode(), backup)

	_, entries, err := readShortcuts(list)
	require.NoError(t, err)
	require.Len(t, entries.block, 2)
	assert.Equal(t, theirs[0].block[0], entries.block[0])
	added := entries.block[1]
	assert.Equal(t, "1", added.key)
	assert.Equal(t, "Émile", added.block.text("appname"))
	assert.Equal(t, `"/opt/my apps/dgames"`, added.block.text("exe"))
	assert.Equal(t, "play ab12", added.block.text("LaunchOptions"))
	number := added.block.number("appid")
	assert.NotZero(t, number&(1<<31))
	pictures := func() []string {
		found, _ := filepath.Glob(filepath.Join(config, "grid/*"))
		for i := range found {
			found[i] = filepath.Base(found[i])[10:]
		}
		return found
	}
	assert.ElementsMatch(t, []string{"p.jpg", "_hero.png", ".png", "_icon.png"}, pictures())
	assert.FileExists(t, added.block.text("icon"))

	renamed := game
	renamed.Name = "Emile"
	assert.True(t, InSteam()["ab12"].Outdated(renamed, program))
	noLogo := game
	noLogo.Art = map[string]string{"grid": cover, "hero": hero}
	assert.False(t, InSteam()["ab12"].Outdated(noLogo, program), "the logo was missing before too")
	noIcon := game
	noIcon.Icon = ""
	assert.True(t, InSteam()["ab12"].Outdated(noIcon, program))
	assert.True(t, InSteam()["ab12"].Outdated(game, "/usr/bin/dgames"), "the app was installed elsewhere")

	// Again, after its cover changed to another type.
	game.Art["grid"] = icon
	assert.True(t, InSteam()["ab12"].Outdated(game, program))
	require.NoError(t, AddToSteam(game, program))
	_, entries, err = readShortcuts(list)
	require.NoError(t, err)
	require.Len(t, entries.block, 2)
	assert.Equal(t, number, entries.block[1].block.number("appid"))
	assert.ElementsMatch(t, []string{"p.png", "_hero.png", ".png", "_icon.png"}, pictures())
	assert.False(t, InSteam()["ab12"].Outdated(game, program))

	require.NoError(t, RemoveFromSteam("ab12"))
	after, err := os.ReadFile(list)
	require.NoError(t, err)
	assert.Equal(t, theirs.encode(), after)
	assert.Empty(t, pictures())
}

func TestSteamListIsLeftAlone(t *testing.T) {
	home := newHome(t)
	setSteamOpen(t, false)
	game := library.Game{ID: "ab12", Name: "Game"}
	require.ErrorIs(t, AddToSteam(game, "/bin/dgames"), errNoAccount)
	list := filepath.Join(newAccount(t, home), "shortcuts.vdf")
	for _, broken := range []string{"\x00shortcuts\x00", "\x00shortcuts\x00\x08", "\x00shortcuts\x00\x08\x08more", "\x08", "\x05a\x00\x08", "\x02appid\x00\x01\x08"} {
		write(t, list, broken)
		require.ErrorIs(t, AddToSteam(game, "/bin/dgames"), errVDF, "%q", broken)
		data, err := os.ReadFile(list)
		require.NoError(t, err)
		assert.Equal(t, broken, string(data))
	}
	require.NoError(t, os.Remove(list))
	setSteamOpen(t, true)
	require.ErrorIs(t, AddToSteam(game, "/bin/dgames"), ErrSteamOpen)
	assert.NoFileExists(t, list)
}
