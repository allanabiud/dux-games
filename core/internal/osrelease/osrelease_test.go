package osrelease

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestFamily(t *testing.T) {
	for content, want := range map[string]string{
		"ID=arch\n": "arch",
		"NAME=CachyOS\nID=cachyos\nID_LIKE=arch\n":  "arch",
		"ID=\"fedora\"\n":                           "fedora",
		"ID=linuxmint\nID_LIKE=\"ubuntu debian\"\n": "ubuntu",
		"ID=gentoo\n":                               "",
	} {
		path := filepath.Join(t.TempDir(), "os-release")
		require.NoError(t, os.WriteFile(path, []byte(content), 0o644))
		assert.Equal(t, want, Family(path), content)
	}
	assert.Empty(t, Family(filepath.Join(t.TempDir(), "missing")))
}
