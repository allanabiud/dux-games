package compat

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/allanabiud/dux-games/core/internal/library"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const list = `TITLE,STORE,CODENAME,UMU_ID,COMMON ACRONYM (Optional),NOTE (Optional),EXE_STRINGS (Optional)
Horizon Zero Dawn™ Complete Edition,egs,Grunion,umu-1151640,,,
Horizon Zero Dawn™ Complete Edition,gog,1209025141,umu-1151640,,,
Known Game,none,none,umu-5,,,
Prey,gog,11,umu-1,,,
Prey,egs,x,umu-2,,,
Bad "Row,gog
Bad ID,gog,12,umu-../../x,,,
`

func TestFixes(t *testing.T) {
	f, dir := setup(t, true, []string{"umu-run", "wine"}, []string{"GE-Proton11-19"})
	proton := filepath.Join(dir, "GE-Proton11-19")
	for name, body := range map[string]string{"umu-database.csv": list, "gamefixes-gog/umu-1151640.py": "", "gamefixes-gog/umu-1.py": ""} {
		path := filepath.Join(proton, "protonfixes", name)
		require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o755))
		require.NoError(t, os.WriteFile(path, []byte(body), 0o644))
	}
	gog := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(gog, "goggame-11.info"), nil, 0o644))

	for name, test := range map[string]struct {
		game library.Game
		want Fixes
	}{
		"title, and the store with a fix": {library.Game{Name: "horizon zero dawn - complete edition"}, Fixes{"Horizon Zero Dawn™ Complete Edition", "umu-1151640", "gog", true}},
		"listed without a fix":            {library.Game{Name: "Known Game"}, Fixes{"Known Game", "umu-5", "", false}},
		"title of two games":              {library.Game{Name: "Prey"}, Fixes{}},
		"GOG's number":                    {library.Game{Name: "Whatever", Exec: filepath.Join(gog, "bin/x.exe")}, Fixes{"Prey", "umu-1", "gog", true}},
		"not a clean ID":                  {library.Game{Name: "Bad ID"}, Fixes{}},
		"unknown":                         {library.Game{Name: "Balatro"}, Fixes{}},
		"no name":                         {library.Game{}, Fixes{}},
	} {
		t.Run(name, func(t *testing.T) {
			test.game.Runner = proton
			got, isProton := f.Fixes(test.game)
			assert.True(t, isProton)
			assert.Equal(t, test.want, got)
		})
	}
	_, isProton := f.Fixes(library.Game{Name: "Known Game", Runner: "wine"})
	assert.False(t, isProton)

	env := func(g library.Game) map[string]string {
		g.Runner, g.Prefix = proton, filepath.Join(t.TempDir(), "p")
		f.UseFixes(&g)
		launch, err := f.Prepare(g)
		require.NoError(t, err)
		return launch.Env
	}
	name := "Horizon Zero Dawn Complete Edition"
	assert.Equal(t, "umu-1151640", env(library.Game{Name: name})["GAMEID"])
	assert.Equal(t, "gog", env(library.Game{Name: name})["STORE"])
	assert.Equal(t, "umu-default", env(library.Game{Name: name, NoFixes: true})["GAMEID"])
	own := env(library.Game{Name: name, Env: map[string]string{"GAMEID": "umu-7"}})
	assert.Equal(t, "umu-7", own["GAMEID"])
	assert.NotContains(t, own, "STORE")
}
