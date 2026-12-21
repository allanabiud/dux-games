package install

import (
	"encoding/binary"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func put(t *testing.T, path string, content []byte) string {
	t.Helper()
	require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o755))
	require.NoError(t, os.WriteFile(path, content, 0o644))
	return path
}

// link makes a .lnk file the way Windows does, with an ID list to skip and a path in both encodings.
func link(target, dir, args string) []byte {
	data := make([]byte, linkHeader)
	binary.LittleEndian.PutUint32(data, linkHeader)
	binary.LittleEndian.PutUint32(data[0x14:], hasIDList|hasLinkInfo|hasDir|hasArguments|isUnicode)
	data = append(data, 3, 0, 'x', 0, 0)

	info := make([]byte, 0x24)
	binary.LittleEndian.PutUint32(info[4:], 0x24)
	binary.LittleEndian.PutUint32(info[0x10:], 0x24)
	info = append(append(info, "?:\\ansi.exe"...), 0)
	binary.LittleEndian.PutUint32(info[0x1c:], uint32(len(info)))
	info = append(info, utf16Bytes(target+"\x00")...)
	binary.LittleEndian.PutUint32(info, uint32(len(info)))
	data = append(data, info...)

	for _, text := range []string{dir, args} {
		units := utf16Bytes(text)
		data = binary.LittleEndian.AppendUint16(data, uint16(len(units)/2))
		data = append(data, units...)
	}
	return data
}

func execs(choices []Choice) []string {
	var out []string
	for _, choice := range choices {
		out = append(out, filepath.Base(choice.Exec))
	}
	return out
}

func TestInspect(t *testing.T) {
	dir := t.TempDir()
	for file, want := range map[string]Info{
		"setup_some_game_1.2_(64bit)_(1234).exe": {Name: "Some Game", Kind: Inno, Platform: "windows"},
		"Other-Game-Installer.exe":               {Name: "Other Game", Kind: NSIS, Platform: "windows"},
		"setup.exe":                              {Name: "setup", Platform: "windows"},
		"Tool x64.msi":                           {Name: "Tool", Kind: MSI, Platform: "windows"},
	} {
		content := map[string]string{Inno: "MZ..Inno Setup Setup Data", NSIS: "MZ..NullsoftInst"}[want.Kind]
		got, err := Inspect(put(t, filepath.Join(dir, file), []byte(content)))
		require.NoError(t, err)
		assert.Equal(t, want, got)
	}
	_, err := Inspect(put(t, filepath.Join(dir, "game.sh"), nil))
	assert.ErrorContains(t, err, "not an installer")
	_, err = Inspect(filepath.Join(dir, "gone.exe"))
	assert.Error(t, err)
}

func TestCommand(t *testing.T) {
	for _, test := range []struct {
		path, kind, dir string
		want            []string
	}{
		{"/a/s.exe", Inno, "/games/Some Game", []string{"/a/s.exe", `/DIR=Z:\games\Some Game`}},
		{"/a/s.exe", NSIS, "/games/Game", []string{"/a/s.exe", `/D=Z:\games\Game`}},
		{"/a/s.exe", NSIS, "/games/Some Game", []string{"/a/s.exe"}},
		{"/a/s.exe", "", "/games/Game", []string{"/a/s.exe"}},
		{"/a/s.msi", MSI, "/games/Game", []string{"msiexec", "/i", `Z:\a\s.msi`}},
	} {
		got, err := Command(test.path, test.kind, test.dir)
		require.NoError(t, err)
		assert.Equal(t, test.want, got)
	}
	assert.Equal(t, []string{"regedit", `Z:\a\fix.reg`}, Program("/a/fix.reg"))
}

func TestFindByShortcut(t *testing.T) {
	prefix := t.TempDir()
	drive := filepath.Join(prefix, "drive_c")
	exe := put(t, filepath.Join(drive, "Games/Fun/bin/play.exe"), nil)
	put(t, filepath.Join(drive, "Games/Fun/unins000.exe"), nil)
	put(t, filepath.Join(drive, "windows/notepad.exe"), nil)
	menu := filepath.Join(drive, "ProgramData/Microsoft/Windows/Start Menu/Programs")
	put(t, filepath.Join(menu, "Fun.lnk"), link(`C:\games\FUN\bin\Play.exe`, `C:\Games\Fun`, `-dir C:\x`))
	put(t, filepath.Join(menu, "Uninstall Fun.lnk"), link(`C:\Games\Fun\unins000.exe`, "", ""))
	put(t, filepath.Join(menu, "Notes.lnk"), link(`C:\windows\notepad.exe`, "", ""))
	put(t, filepath.Join(menu, "Broken.lnk"), link(`C:\gone.exe`, "", "")[:90])

	found := Find("Fun", prefix, t.TempDir(), nil)
	require.NotEmpty(t, found)
	assert.Equal(t, Choice{Name: "Fun", Exec: exe, Args: `-dir C:\\x`, Dir: filepath.Join(drive, "Games/Fun")}, found[0])
	assert.Equal(t, []string{"play.exe", "play.exe"}, execs(found))
}

func TestFindReadsGOG(t *testing.T) {
	dir := t.TempDir()
	put(t, filepath.Join(dir, "Config.exe"), nil)
	exe := put(t, filepath.Join(dir, "bin/Game.exe"), nil)
	put(t, filepath.Join(dir, "goggame-1.info"), []byte(`{"playTasks": [
		{"type": "FileTask", "name": "Settings", "path": "Config.exe"},
		{"type": "URLTask", "name": "Web", "path": "x"},
		{"type": "FileTask", "name": "Escape", "path": "..\\..\\x.exe"},
		{"type": "FileTask", "name": "The Game", "path": "BIN\\game.exe", "isPrimary": true, "workingDir": "bin"}
	]}`))
	found := Find("x", t.TempDir(), dir, nil)
	require.Len(t, found, 2)
	assert.Equal(t, Choice{Name: "The Game", Exec: exe, Dir: filepath.Dir(exe)}, found[0])
	assert.Equal(t, "Settings", found[1].Name)
}

func TestFindRatesNewPrograms(t *testing.T) {
	prefix, dir := t.TempDir(), t.TempDir()
	put(t, filepath.Join(prefix, "drive_c/Program Files/Internet Explorer/iexplore.exe"), nil)
	put(t, filepath.Join(dir, "old.exe"), nil)
	before := Programs(dir)
	for _, name := range []string{"GameConfig.exe", "Super Game.exe", "UnityCrashHandler64.exe", "redist/vcredist_x64.exe", "tools/other.exe"} {
		put(t, filepath.Join(dir, name), nil)
	}
	found := execs(Find("Super Game", prefix, dir, before))
	require.NotEmpty(t, found)
	assert.Equal(t, "Super Game.exe", found[0])
	assert.ElementsMatch(t, []string{"Super Game.exe", "GameConfig.exe", "other.exe"}, found)
	assert.Empty(t, Find("Super Game", t.TempDir(), t.TempDir(), nil))
}

func FuzzParseShortcut(f *testing.F) {
	f.Add(link(`C:\a.exe`, `C:\`, "-x"))
	f.Fuzz(func(_ *testing.T, data []byte) { parseShortcut(data) })
}
