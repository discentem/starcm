package file

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/discentem/starcm/functions/base"

	"github.com/spf13/afero"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// tree lists everything under dir with its content, to show nothing changed.
func tree(t *testing.T, dir string) map[string]string {
	t.Helper()
	out := map[string]string{}
	require.NoError(t, filepath.WalkDir(dir, func(p string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			out[p] = "dir"
			return nil
		}
		b, err := os.ReadFile(p)
		out[p] = string(b)
		return err
	}))
	return out
}

func TestWhatIfChangesNothing(t *testing.T) {
	dir := t.TempDir()
	at := func(name string) string { return filepath.Join(dir, name) }
	require.NoError(t, os.WriteFile(at("old"), []byte("a\nb\n"), 0o644))
	require.NoError(t, os.WriteFile(at("src"), []byte("a\nc\n"), 0o644))
	require.NoError(t, os.WriteFile(at("bin"), []byte{0, 1, 2}, 0o644))

	cases := []struct {
		name    string
		args    []any
		changed bool
		want    []string
	}{
		{"create", []any{"path", at("new"), "content", "x\n"}, true, []string{"would create file", "+x\n"}},
		{"update", []any{"path", at("old"), "content", "a\nc\n"}, true, []string{"would update file", "-b\n+c\n"}},
		{"same", []any{"path", at("old"), "content", "a\nb\n"}, false, []string{"already exists"}},
		{"missing parent", []any{"path", at("sub/new"), "content", "x\n", "create_dirs", true}, true, []string{"would create file"}},
		{"delete", []any{"path", at("old"), "action", "delete"}, true, []string{"would delete file"}},
		{"delete nothing", []any{"path", at("new"), "action", "delete"}, false, []string{"does not exist"}},
		{"copy", []any{"path", at("old"), "source", at("src")}, true, []string{"would copy", "-b\n+c\n"}},
		{"copy same", []any{"path", at("src"), "source", at("src")}, false, []string{"already matches"}},
		{"copy into missing parent", []any{"path", at("sub/new"), "source", at("src"), "create_dirs", true}, true, []string{"would copy", "+c\n"}},
		{"binary", []any{"path", at("new"), "source", at("bin")}, true, []string{"would copy"}},
	}
	before := tree(t, dir)
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			a := &fileAction{fsys: afero.NewOsFs(), goos: "linux"}
			r, err := call(a, kw(append(c.args, "what_if", true)...))
			require.NoError(t, err)
			assert.Equal(t, c.changed, r.Changed)
			assert.NotContains(t, *r.Message, "\n")
			shown := *r.Message
			if r.Diff != nil {
				shown += "\n" + *r.Diff
			}
			for _, want := range c.want {
				assert.Contains(t, shown, want)
			}
			assert.Equal(t, before, tree(t, dir))
		})
	}
}

// A what_if run fails wherever the real one would.
func TestWhatIfStillChecks(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "src")
	require.NoError(t, os.WriteFile(src, []byte("a"), 0o644))
	a := &fileAction{fsys: afero.NewOsFs(), goos: "linux"}
	for want, args := range map[string][]any{
		"create_dirs is false": {"path", filepath.Join(dir, "sub", "f"), "content", "x"},
		"not the expected": {"path", filepath.Join(dir, "f"), "source", src,
			"sha256", "0000000000000000000000000000000000000000000000000000000000000000"},
	} {
		_, err := call(a, kw(append(args, "what_if", true)...))
		assert.ErrorContains(t, err, want)
	}
}

func TestModeIsEnforced(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows only keeps a read-only bit")
	}
	path := filepath.Join(t.TempDir(), "f")
	a := &fileAction{fsys: afero.NewOsFs(), goos: runtime.GOOS}
	run := func(args ...any) *base.Result {
		t.Helper()
		r, err := call(a, kw(append([]any{"path", path}, args...)...))
		require.NoError(t, err)
		return r
	}
	check := func(content string, mode os.FileMode) {
		t.Helper()
		info, err := os.Stat(path)
		require.NoError(t, err)
		assert.Equal(t, mode, info.Mode().Perm())
		b, err := os.ReadFile(path)
		require.NoError(t, err)
		assert.Equal(t, content, string(b))
	}

	// Looser than the usual umask allows, so it has to be set after creating.
	assert.True(t, run("content", "a", "mode", 0o666).Changed)
	check("a", 0o666)
	assert.False(t, run("content", "a", "mode", 0o666).Changed)

	r := run("content", "a", "mode", 0o755, "what_if", true)
	assert.True(t, r.Changed)
	assert.Contains(t, *r.Message, "would change mode")
	check("a", 0o666)
	assert.True(t, run("content", "a", "mode", 0o755).Changed)
	check("a", 0o755)

	// Without mode, permissions are left alone.
	assert.False(t, run("content", "a").Changed)
	assert.True(t, run("content", "b").Changed)
	check("b", 0o755)

	// A read-only mode can still have its content updated.
	assert.True(t, run("content", "c", "mode", 0o444).Changed)
	check("c", 0o444)
	assert.True(t, run("content", "d", "mode", 0o444).Changed)
	check("d", 0o444)
	assert.False(t, run("content", "d", "mode", 0o444).Changed)
}
