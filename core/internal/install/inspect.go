// Package install knows Windows and Linux installers, and finds the game one of them left behind.
package install

import (
	"bytes"
	"debug/pe"
	"encoding/binary"
	"errors"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"unicode/utf16"

	"github.com/allanabiud/dux-games/core/internal/library"
)

const (
	Inno = "inno"
	NSIS = "nsis"
	MSI  = "msi"
	// GOG is unpacked by the app itself, and Script is any other Linux installer.
	GOG    = "gog"
	Script = "script"

	markerRange  = 2 << 20
	maxResources = 64 << 20
)

// Info is what an installer tells about itself before it runs.
type Info struct {
	Name string `json:"name"`
	Kind string `json:"kind"`
	// Platform is that of the library.
	Platform string `json:"platform"`
	License  bool   `json:"license"`
}

func Inspect(path string) (Info, error) {
	info, err := os.Stat(path)
	if err != nil {
		return Info{}, err
	}
	if !info.Mode().IsRegular() {
		return Info{}, errors.New("the installer is not a file")
	}
	switch strings.ToLower(filepath.Ext(path)) {
	case ".msi":
		return Info{Name: nameFromFile(path), Kind: MSI, Platform: library.Windows}, nil
	case ".exe":
	default:
		return inspectLinux(path)
	}
	name := productName(path)
	if name == "" {
		name = nameFromFile(path)
	}
	return Info{Name: name, Kind: kindOf(path), Platform: library.Windows}, nil
}

func kindOf(path string) string {
	file, err := os.Open(path)
	if err != nil {
		return ""
	}
	defer file.Close()
	head, _ := io.ReadAll(io.LimitReader(file, markerRange))
	switch {
	case bytes.Contains(head, []byte("Inno Setup")):
		return Inno
	case bytes.Contains(head, []byte("NullsoftInst")), bytes.Contains(head, []byte("Nullsoft.NSIS")):
		return NSIS
	}
	return ""
}

// productName reads the version details, which Explorer shows in the properties of a file.
func productName(path string) string {
	file, err := pe.Open(path)
	if err != nil {
		return ""
	}
	defer file.Close()
	section := file.Section(".rsrc")
	if section == nil || section.Size > maxResources {
		return ""
	}
	data, err := section.Data()
	if err != nil {
		return ""
	}
	key := utf16Bytes("ProductName\x00")
	at := bytes.Index(data, key)
	if at < 0 {
		return ""
	}
	name := readUTF16(bytes.TrimLeft(data[at+len(key):min(len(data), at+len(key)+512)], "\x00"))
	name = strings.TrimSpace(strings.NewReplacer("®", "", "™", "").Replace(name))
	switch strings.ToLower(name) {
	case "", "setup", "installer", "install":
		return ""
	}
	return name
}

var (
	noise   = regexp.MustCompile(`(?i)\b(setup|installer|install|windows|win(32|64)?|x64|x86|64bit|32bit)\b`)
	version = regexp.MustCompile(`(?i)\bv?\d+(\.\d+)+\w*\b`)
	extras  = regexp.MustCompile(`[(\[][^)\]]*[)\]]`)
)

// nameFromFile makes "Some Game" out of setup_some_game_1.2_(64bit)_(1234).exe.
func nameFromFile(path string) string {
	base := strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
	name := extras.ReplaceAllString(strings.NewReplacer("_", " ", "-", " ").Replace(base), " ")
	name = noise.ReplaceAllString(version.ReplaceAllString(name, " "), " ")
	words := strings.Fields(name)
	for i, word := range words {
		runes := []rune(word)
		words[i] = strings.ToUpper(string(runes[0])) + string(runes[1:])
	}
	if len(words) == 0 {
		return base
	}
	return strings.Join(words, " ")
}

// TakesFolder tells whether the installer can be told where to install. NSIS cannot be given a path with spaces, as
// it wants it without quotes.
func TakesFolder(kind, dir string) bool {
	return kind == Inno || kind == GOG || kind == NSIS && !strings.ContainsAny(dir, " \t")
}

// Command is what has to run, through Wine or Proton for a Windows installer.
func Command(path, kind, dir string) ([]string, error) {
	if kind == Script {
		return linuxCommand(path)
	}
	command := Program(path)
	switch {
	case dir == "" || !TakesFolder(kind, dir):
	case kind == Inno:
		command = append(command, "/DIR="+ToWindows(dir))
	case kind == NSIS:
		command = append(command, "/D="+ToWindows(dir))
	}
	return command, nil
}

// Program is how Windows opens a file that may not be a program itself.
func Program(path string) []string {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".msi":
		return []string{"msiexec", "/i", ToWindows(path)}
	case ".reg":
		return []string{"regedit", ToWindows(path)}
	}
	return []string{path}
}

// ToWindows uses the drive every prefix has for the whole file system.
func ToWindows(path string) string { return "Z:" + strings.ReplaceAll(path, "/", `\`) }

func utf16Bytes(s string) []byte {
	var out []byte
	for _, unit := range utf16.Encode([]rune(s)) {
		out = binary.LittleEndian.AppendUint16(out, unit)
	}
	return out
}

// readUTF16 stops at the first zero.
func readUTF16(data []byte) string {
	var units []uint16
	for ; len(data) >= 2; data = data[2:] {
		unit := binary.LittleEndian.Uint16(data)
		if unit == 0 {
			break
		}
		units = append(units, unit)
	}
	return string(utf16.Decode(units))
}
