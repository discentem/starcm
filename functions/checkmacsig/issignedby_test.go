package checkmacsig

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/discentem/starcm/functions/base"
	"github.com/discentem/starcm/libraries/macsig"
	shelllib "github.com/discentem/starcm/libraries/shell"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.starlark.net/starlark"
)

const (
	hashicorp = "Developer ID Application: Hashicorp, Inc. (D38WU7D763)"
	exampleCo = "Developer ID Application: Example Corp (ABCDE12345)"
)

// fakeCodesign answers codesign for hashicorp-signed code.
type fakeCodesign struct {
	pending     []string
	display     string
	modified    bool // codesign --verify fails
	notarized   bool
	notarizedQs int
}

var _ shelllib.Executor = (*fakeCodesign)(nil)

func (f *fakeCodesign) Command(name string, args ...string) {
	f.pending = append([]string{name}, args...)
}
func (f *fakeCodesign) Stream(...io.WriteCloser) error { return errors.New("not used") }
func (f *fakeCodesign) ExitCode() (int, error)         { return 0, errors.New("not used") }

func (f *fakeCodesign) CombinedOutput() ([]byte, error) {
	args := f.pending[1:]
	devID, _ := macsig.Requirement(macsig.StatusDeveloperID, hashicorp, "D38WU7D763")
	switch {
	case args[0] == "--verify":
		for _, a := range args {
			switch a {
			case "-R=" + devID:
				return nil, nil
			case "-R=notarized":
				f.notarizedQs++
				if f.notarized {
					return nil, nil
				}
				return []byte("failed to satisfy specified code requirement(s)"), errors.New("exit status 3")
			}
			if strings.HasPrefix(a, "-R=") {
				return []byte("failed to satisfy specified code requirement(s)"), errors.New("exit status 3")
			}
		}
		if f.modified {
			return []byte("a sealed resource is missing or invalid"), errors.New("exit status 1")
		}
		return nil, nil
	case args[0] == "-dvvv":
		return []byte(f.display), nil
	case args[0] == "-d":
		prefix := strings.TrimPrefix(args[1], "--extract-certificates=")
		for i, c := range []string{"leaf", "intermediate", "root"} {
			if err := os.WriteFile(prefix+strconv.Itoa(i), []byte(c), 0o600); err != nil {
				return nil, err
			}
		}
		return nil, nil
	}
	return nil, errors.New("unexpected codesign arguments")
}

func isSignedBy(t *testing.T, f *fakeCodesign, goos string, kwargs ...any) (starlark.Value, error) {
	t.Helper()
	a := &isSignedByAction{executor: f, goos: goos}
	return base.NewQuery(context.Background(), "is_signed_by", isSignedByArgs, a.run).Call(nil, nil, kw(kwargs...))
}

func TestIsSignedBy(t *testing.T) {
	display, err := os.ReadFile(filepath.Join("..", "..", "libraries", "macsig", "testdata", "codesign-developer-id.txt"))
	require.NoError(t, err)
	app := t.TempDir() // stands in for an app bundle: it just has to exist
	newFake := func() *fakeCodesign { return &fakeCodesign{display: string(display), notarized: true} }

	got, err := isSignedBy(t, newFake(), "darwin", "path", app, "signer", hashicorp)
	require.NoError(t, err)
	assert.Equal(t, starlark.True, got)

	for name, tc := range map[string]struct {
		f      *fakeCodesign
		path   string
		signer string
		extra  []any
	}{
		"another signer":      {newFake(), app, exampleCo, nil},
		"missing path":        {newFake(), filepath.Join(app, "nope.app"), hashicorp, nil},
		"modified bundle":     {&fakeCodesign{display: string(display), modified: true}, app, hashicorp, nil},
		"not notarized, need": {&fakeCodesign{display: string(display)}, app, hashicorp, []any{"require_notarized", true}},
	} {
		t.Run(name, func(t *testing.T) {
			got, err := isSignedBy(t, tc.f, "darwin", append([]any{"path", tc.path, "signer", tc.signer}, tc.extra...)...)
			require.NoError(t, err, "a failed check is False, not an error")
			assert.Equal(t, starlark.False, got)
		})
	}

	// Notarization is optional: not notarized is still True unless required.
	got, err = isSignedBy(t, &fakeCodesign{display: string(display)}, "darwin", "path", app, "signer", hashicorp)
	require.NoError(t, err)
	assert.Equal(t, starlark.True, got)

	// Bad calls are errors, not False.
	_, err = isSignedBy(t, newFake(), "darwin", "path", app, "signer", " ")
	assert.ErrorContains(t, err, "signer must name")
	_, err = isSignedBy(t, newFake(), "linux", "path", app, "signer", hashicorp)
	assert.ErrorContains(t, err, "only works on macOS")
}
