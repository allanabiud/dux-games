package install

import (
	"encoding/binary"
	"os"
	"path/filepath"
	"strings"
)

const (
	maxShortcut = 1 << 20

	linkHeader   = 0x4c
	hasIDList    = 1 << 0
	hasLinkInfo  = 1 << 1
	hasName      = 1 << 2
	hasRelative  = 1 << 3
	hasDir       = 1 << 4
	hasArguments = 1 << 5
	isUnicode    = 1 << 7
)

// shortcut is what a .lnk file starts, with Windows paths.
type shortcut struct {
	target, args, dir string
}

func readShortcut(path string) (shortcut, bool) {
	info, err := os.Stat(path)
	if err != nil || info.Size() > maxShortcut {
		return shortcut{}, false
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return shortcut{}, false
	}
	return parseShortcut(data)
}

// parseShortcut follows [MS-SHLLINK]. Files come from anyone's installer, so every length is checked.
func parseShortcut(data []byte) (s shortcut, ok bool) {
	if len(data) < linkHeader || binary.LittleEndian.Uint32(data) != linkHeader {
		return s, false
	}
	flags := binary.LittleEndian.Uint32(data[0x14:])
	data = data[linkHeader:]
	if flags&hasIDList != 0 {
		if len(data) < 2 {
			return s, false
		}
		size := 2 + int(binary.LittleEndian.Uint16(data))
		if size > len(data) {
			return s, false
		}
		data = data[size:]
	}
	if flags&hasLinkInfo != 0 {
		if len(data) < 4 {
			return s, false
		}
		size := binary.LittleEndian.Uint32(data)
		if size < 4 || uint64(size) > uint64(len(data)) {
			return s, false
		}
		s.target = linkTarget(data[:size])
		data = data[size:]
	}
	for _, field := range []struct {
		flag uint32
		into *string
	}{{hasName, new(string)}, {hasRelative, new(string)}, {hasDir, &s.dir}, {hasArguments, &s.args}} {
		if flags&field.flag == 0 {
			continue
		}
		if len(data) < 2 {
			return s, s.target != ""
		}
		size := int(binary.LittleEndian.Uint16(data))
		if flags&isUnicode != 0 {
			size *= 2
		}
		data = data[2:]
		if size > len(data) {
			return s, s.target != ""
		}
		if flags&isUnicode != 0 {
			*field.into = readUTF16(data[:size])
		} else {
			*field.into = string(data[:size])
		}
		data = data[size:]
	}
	return s, s.target != ""
}

func linkTarget(info []byte) string {
	field := func(at int) int {
		if len(info) < at+4 {
			return 0
		}
		offset := binary.LittleEndian.Uint32(info[at:])
		if uint64(offset) >= uint64(len(info)) {
			return 0
		}
		return int(offset)
	}
	if header := field(4); header >= 0x24 {
		if at := field(0x1c); at > 0 {
			return readUTF16(info[at:])
		}
	}
	if at := field(0x10); at > 0 {
		text, _, _ := strings.Cut(string(info[at:]), "\x00")
		return text
	}
	return ""
}

// toLinux finds the file a Windows path means, which does not care about upper and lower case.
func toLinux(prefix, path string) (string, bool) {
	if len(path) < 3 || path[1] != ':' {
		return "", false
	}
	drive := strings.ToLower(path[:2])
	at, err := filepath.EvalSymlinks(filepath.Join(prefix, "dosdevices", drive))
	if err != nil {
		if drive != "c:" {
			return "", false
		}
		at = filepath.Join(prefix, "drive_c")
	}
	for _, part := range strings.FieldsFunc(path[2:], func(r rune) bool { return r == '\\' || r == '/' }) {
		if part == "." || part == ".." {
			return "", false
		}
		next := filepath.Join(at, part)
		if _, err := os.Lstat(next); err != nil {
			next = ignoreCase(at, part)
		}
		if next == "" {
			return "", false
		}
		at = next
	}
	return at, true
}

func ignoreCase(dir, name string) string {
	entries, _ := os.ReadDir(dir)
	for _, entry := range entries {
		if strings.EqualFold(entry.Name(), name) {
			return filepath.Join(dir, entry.Name())
		}
	}
	return ""
}
