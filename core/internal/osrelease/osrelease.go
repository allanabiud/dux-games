// Package osrelease tells which distribution the system is, or is like, to name its packages.
package osrelease

import (
	"bufio"
	"os"
	"strings"
)

const Path = "/etc/os-release"

// Family is the first of arch, fedora, debian and ubuntu that the system is or is like, or empty.
func Family(path string) string {
	file, err := os.Open(path)
	if err != nil {
		return ""
	}
	defer file.Close()
	var ids []string
	lines := bufio.NewScanner(file)
	for lines.Scan() {
		key, value, _ := strings.Cut(lines.Text(), "=")
		if key == "ID" || key == "ID_LIKE" {
			ids = append(ids, strings.Fields(strings.Trim(value, `"'`))...)
		}
	}
	for _, id := range ids {
		switch id {
		case "arch", "fedora", "debian", "ubuntu":
			return id
		}
	}
	return ""
}
