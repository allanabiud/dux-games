package compat

import (
	"bufio"
	"debug/elf"
	"encoding/binary"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// Graphics tells whether 32-bit games can draw. Many Windows games and older Linux ones are 32-bit, and fail to start
// without a word when the drivers are missing. Packages names what to install on this system.
type Graphics struct {
	OpenGL32 bool   `json:"openGL32"`
	Vulkan32 bool   `json:"vulkan32"`
	Packages string `json:"packages"`
}

// libraryDirs are where systems keep 32-bit libraries. On Fedora's /usr/lib they are, on Arch's they are not, so every
// file is checked for its class.
// i386 is the machine of 32-bit Windows programs.
const i386 = 0x14c

var libraryDirs = []string{"/usr/lib32", "/usr/lib/i386-linux-gnu", "/usr/lib"}

func CheckGraphics() Graphics {
	return Graphics{
		OpenGL32: has32Bit(libraryDirs, "libGLX_mesa.so.0", "libGLX_nvidia.so.0", "libGL.so.1"),
		Vulkan32: has32Bit(libraryDirs, "libvulkan.so.1") && has32Bit(libraryDirs, "libvulkan_*.so", "libGLX_nvidia.so.0"),
		Packages: driverPackages("/etc/os-release"),
	}
}

func has32Bit(dirs []string, patterns ...string) bool {
	for _, dir := range dirs {
		for _, pattern := range patterns {
			found, _ := filepath.Glob(filepath.Join(dir, pattern))
			for _, path := range found {
				if Is32Bit(path) {
					return true
				}
			}
		}
	}
	return false
}

// Is32Bit reads only the first bytes of the file: ELF's mark and class.
func Is32Bit(path string) bool {
	file, err := os.Open(path)
	if err != nil {
		return false
	}
	defer file.Close()
	header := make([]byte, 5)
	if _, err := io.ReadFull(file, header); err != nil {
		return false
	}
	return string(header[:4]) == elf.ELFMAG && elf.Class(header[4]) == elf.ELFCLASS32
}

// Is32BitWindows tells a 32-bit Windows program by the machine in its PE header.
func Is32BitWindows(path string) bool {
	file, err := os.Open(path)
	if err != nil {
		return false
	}
	defer file.Close()
	header := make([]byte, 64)
	if _, err := io.ReadFull(file, header); err != nil || string(header[:2]) != "MZ" {
		return false
	}
	pe := make([]byte, 6)
	if _, err := file.ReadAt(pe, int64(binary.LittleEndian.Uint32(header[60:]))); err != nil {
		return false
	}
	return string(pe[:4]) == "PE\x00\x00" && binary.LittleEndian.Uint16(pe[4:]) == i386
}

func driverPackages(osRelease string) string {
	file, err := os.Open(osRelease)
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
		case "arch":
			return "lib32-mesa lib32-vulkan-radeon lib32-vulkan-intel"
		case "fedora":
			return "mesa-dri-drivers.i686 mesa-vulkan-drivers.i686"
		case "debian", "ubuntu":
			return "libgl1-mesa-dri:i386 mesa-vulkan-drivers:i386"
		}
	}
	return ""
}
