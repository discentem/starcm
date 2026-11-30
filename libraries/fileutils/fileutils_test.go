package fileutils

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSwapDir(t *testing.T) {
	d := t.TempDir()
	mk := func(name, content string) string {
		p := filepath.Join(d, name)
		require.NoError(t, os.MkdirAll(p, 0o755))
		require.NoError(t, os.WriteFile(filepath.Join(p, "f"), []byte(content), 0o644))
		return p
	}
	read := func(p string) string { b, _ := os.ReadFile(filepath.Join(p, "f")); return string(b) }

	// replaces an existing directory
	final, fresh := mk("final", "old"), mk("fresh", "new")
	require.NoError(t, SwapDir(fresh, final, filepath.Join(d, "bak")))
	assert.Equal(t, "new", read(final))
	assert.NoDirExists(t, filepath.Join(d, "bak"))
	assert.NoDirExists(t, fresh)

	// no existing directory
	fresh2 := mk("fresh2", "x")
	require.NoError(t, SwapDir(fresh2, filepath.Join(d, "brandnew"), filepath.Join(d, "bak")))
	assert.Equal(t, "x", read(filepath.Join(d, "brandnew")))

	// failure restores the old one
	assert.Error(t, SwapDir(filepath.Join(d, "does-not-exist"), final, filepath.Join(d, "bak")))
	assert.Equal(t, "new", read(final))
}
