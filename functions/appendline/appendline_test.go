package appendline

import (
	"context"
	"path/filepath"
	"strconv"
	"testing"

	"github.com/spf13/afero"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.starlark.net/starlark"
	"go.starlark.net/syntax"
)

func run(t *testing.T, fsys afero.Fs, expr string) (starlark.Value, error) {
	t.Helper()
	env := starlark.StringDict{"append": starlark.NewBuiltin("append", New(context.Background(), fsys).Function())}
	return starlark.EvalOptions(&syntax.FileOptions{}, &starlark.Thread{}, "test.star", expr, env)
}

// testPath is an absolute path on any OS, which "/f" isn't on Windows.
func testPath(t *testing.T) string {
	return filepath.Join(t.TempDir(), "f")
}

func TestAppend(t *testing.T) {
	cases := []struct {
		name, start, args, want string
	}{
		{"at the end", "a\n", `line = "b"`, "a\nb\n"},
		{"no final newline", "a", `line = "b"`, "a\nb\n"},
		{"empty file", "", `line = "b"`, "b\n"},
		{"already there", "b\na\n", `line = "b"`, "b\na\n"},
		{"part of a line does not count", "abc\n", `line = "b"`, "abc\nb\n"},
		{"before", "a\nc\n", `line = "b", before = "c"`, "a\nb\nc\n"},
		{"keeps CRLF", "a\r\n", `line = "b"`, "a\r\nb\r\n"},
		{"what_if writes nothing", "a\n", `line = "b", what_if = True`, "a\n"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			fsys := afero.NewMemMapFs()
			path := testPath(t)
			require.NoError(t, afero.WriteFile(fsys, path, []byte(c.start), 0o644))
			// Twice: a second run must not add the line again.
			for range 2 {
				_, err := run(t, fsys, `append(label = "x", path = `+strconv.Quote(path)+`, `+c.args+`)`)
				require.NoError(t, err)
			}
			got, err := afero.ReadFile(fsys, path)
			require.NoError(t, err)
			assert.Equal(t, c.want, string(got))
		})
	}
}

func TestAppendErrors(t *testing.T) {
	fsys := afero.NewMemMapFs()
	path := testPath(t)
	require.NoError(t, afero.WriteFile(fsys, path, []byte("a\n"), 0o644))
	have, missing := strconv.Quote(path), strconv.Quote(path+"-missing")
	for args, want := range map[string]string{
		`path = ` + missing + `, line = "b"`:              "does not exist",
		`path = ` + have + `, line = "b\nc"`:              "single line",
		`path = ` + have + `, line = "b", before = "zzz"`: "to add it before",
	} {
		_, err := run(t, fsys, `append(label = "x", `+args+`)`)
		assert.ErrorContains(t, err, want, args)
	}
}
