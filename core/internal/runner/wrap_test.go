package runner

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/allanabiud/dux-games/core/internal/library"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestWrap(t *testing.T) {
	bin := t.TempDir()
	t.Setenv("PATH", bin)
	for _, name := range []string{"gamescope", "mangohud"} {
		require.NoError(t, os.WriteFile(filepath.Join(bin, name), nil, 0o755))
	}
	assert.Equal(t, map[string]bool{"gamemode": false, "gamescope": true, "mangohud": true}, Installed())
	for want, game := range map[string]library.Game{
		"":                        {},
		"env A=b":                 {Wrapper: "env A=b", Gamescope: "-f"},
		"nice mangohud":           {Wrapper: "nice", Tools: []string{"mangohud"}},
		"gamescope -f -r 60 --":   {Gamescope: "-f -r 60", Tools: []string{"gamescope"}},
		"gamescope --mangoapp --": {Tools: []string{"mangohud", "gamescope"}},
	} {
		got, err := Wrap(game)
		require.NoError(t, err)
		assert.Equal(t, want, strings.Join(got, " "))
	}
	_, err := Wrap(library.Game{Name: "x", Tools: []string{"gamemode"}})
	assert.ErrorContains(t, err, "not installed")
}
