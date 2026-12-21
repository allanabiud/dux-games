package compat

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// elfHeader is enough of an ELF file for its class to be read.
func elfHeader(class byte) []byte { return []byte{0x7f, 'E', 'L', 'F', class, 1, 1, 0} }

func TestHas32Bit(t *testing.T) {
	lib32, lib := t.TempDir(), t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(lib, "libGL.so.1"), elfHeader(2), 0o644))
	require.NoError(t, os.WriteFile(filepath.Join(lib, "libvulkan.so.1"), []byte("not a library"), 0o644))
	dirs := []string{filepath.Join(lib32, "missing"), lib}
	assert.False(t, has32Bit(dirs, "libGL.so.1"))
	assert.False(t, has32Bit(dirs, "libvulkan.so.1"))

	require.NoError(t, os.WriteFile(filepath.Join(lib32, "libvulkan_intel.so"), elfHeader(1), 0o644))
	assert.True(t, has32Bit(append(dirs, lib32), "libvulkan_*.so"))
}

func TestDriverPackages(t *testing.T) {
	path := filepath.Join(t.TempDir(), "os-release")
	require.NoError(t, os.WriteFile(path, []byte("ID=fedora\n"), 0o644))
	assert.Equal(t, "mesa-dri-drivers.i686 mesa-vulkan-drivers.i686", driverPackages(path))
	assert.Empty(t, driverPackages(filepath.Join(t.TempDir(), "missing")))
}

func TestIs32BitWindows(t *testing.T) {
	program := func(machine uint16) string {
		data := make([]byte, 200)
		copy(data, "MZ")
		data[60] = 128
		copy(data[128:], "PE\x00\x00")
		data[132], data[133] = byte(machine), byte(machine>>8)
		path := filepath.Join(t.TempDir(), "game.exe")
		require.NoError(t, os.WriteFile(path, data, 0o644))
		return path
	}
	assert.True(t, Is32BitWindows(program(0x14c)))
	assert.False(t, Is32BitWindows(program(0x8664)))
	assert.False(t, Is32BitWindows(filepath.Join(t.TempDir(), "missing.exe")))
	short := filepath.Join(t.TempDir(), "short.exe")
	require.NoError(t, os.WriteFile(short, []byte("MZ"), 0o644))
	assert.False(t, Is32BitWindows(short))
}
