package macarchive

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"

	shelllib "github.com/discentem/starcm/libraries/shell"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSniff(t *testing.T) {
	d := t.TempDir()
	z := filepath.Join(d, "noext")
	require.NoError(t, os.WriteFile(z, []byte("PK\x03\x04rest"), 0o600))
	f, err := Sniff(z)
	require.NoError(t, err)
	assert.Equal(t, Zip, f)

	img := filepath.Join(d, "a.zip") // the name lies
	require.NoError(t, os.WriteFile(img, []byte("koly...."), 0o600))
	f, err = Sniff(img)
	require.NoError(t, err)
	assert.Equal(t, DiskImg, f)
}

// A real zip, made and unpacked with ditto, keeps a symlink inside the
// bundle, which is what a pure-Go unzip would lose.
func TestExtractAppFromZip(t *testing.T) {
	if runtime.GOOS != "darwin" {
		t.Skip("needs ditto")
	}
	d := t.TempDir()
	app := filepath.Join(d, "src", "Tool.app", "Contents")
	require.NoError(t, os.MkdirAll(app, 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(app, "real"), []byte("x"), 0o644))
	require.NoError(t, os.Symlink("real", filepath.Join(app, "link")))
	zipPath := filepath.Join(d, "tool")
	require.NoError(t, exec.Command("ditto", "-ck", "--keepParent", filepath.Join(d, "src", "Tool.app"), zipPath).Run())

	work, stage := filepath.Join(d, "work"), filepath.Join(d, "stage")
	require.NoError(t, os.MkdirAll(work, 0o755))
	require.NoError(t, os.MkdirAll(stage, 0o755))
	got, err := Unpacker{Executor: &shelllib.RealExecutor{}}.ExtractApp(zipPath, "Tool", work, stage)
	require.NoError(t, err)
	assert.Equal(t, filepath.Join(stage, "Tool.app"), got)
	target, err := os.Readlink(filepath.Join(got, "Contents", "link"))
	require.NoError(t, err)
	assert.Equal(t, "real", target)

	_, err = Unpacker{Executor: &shelllib.RealExecutor{}}.ExtractApp(zipPath, "Missing", work, stage)
	assert.ErrorContains(t, err, "Missing.app not found")
}
