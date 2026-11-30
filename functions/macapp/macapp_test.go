package macapp

import (
	"context"
	"errors"
	"io"
	"testing"

	shelllib "github.com/discentem/starcm/libraries/shell"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.starlark.net/starlark"
)

type noExec struct{}

func (noExec) Command(string, ...string)       {}
func (noExec) CombinedOutput() ([]byte, error) { return nil, errors.New("must not run") }
func (noExec) Stream(...io.WriteCloser) error  { return errors.New("not used") }
func (noExec) ExitCode() (int, error)          { return 0, errors.New("not used") }

var _ shelllib.Executor = noExec{}

func call(t *testing.T, goos string, kw ...string) error {
	t.Helper()
	var kwargs []starlark.Tuple
	for i := 0; i < len(kw); i += 2 {
		kwargs = append(kwargs, starlark.Tuple{starlark.String(kw[i]), starlark.String(kw[i+1])})
	}
	kwargs = append(kwargs, starlark.Tuple{starlark.String("label"), starlark.String("t")})
	a := &appAction{kind: KindDMG, executor: noExec{}, goos: goos}
	_, err := a.module(context.Background()).Call(nil, nil, kwargs)
	return err
}

func TestArgumentChecks(t *testing.T) {
	good := []string{"source", "https://example.com/A.dmg", "app", "A", "signer", "Developer ID Application: A (ABCDE12345)"}
	with := func(k, v string) []string { return append(append([]string{}, good...), k, v) }

	assert.ErrorContains(t, call(t, "linux", good...), "install_mac_dmg() only works on macOS")
	assert.ErrorContains(t, call(t, "darwin", "source", "https://e.com/A.dmg", "app", "../A", "signer", "Developer ID Application: A (ABCDE12345)"), "bundle name")
	assert.ErrorContains(t, call(t, "darwin", "source", "https://e.com/A.dmg", "app", "A", "signer", " "), "signer must name")
	assert.ErrorContains(t, call(t, "darwin", "source", "https://e.com/A.dmg", "app", "A", "signer", "Developer ID Application: A"), "Team ID")
	assert.ErrorContains(t, call(t, "darwin", "source", "https://e.com/A.dmg", "app", "A", "signer", "Developer ID Installer: A (ABCDE12345)"), "Team ID")
	assert.ErrorContains(t, call(t, "darwin", "source", "http://e.com/A.dmg", "app", "A", "signer", "Developer ID Application: A (ABCDE12345)"), "https://")
	assert.ErrorContains(t, call(t, "darwin", "source", "https://e.com/A.dmg", "app", "A"), "signer must name")
	// opting out needs a pin, and can't be combined with a signer
	assert.ErrorContains(t, callBool(t, "source", "https://e.com/A.dmg", "app", "A"), "pass sha256 or signature")
	assert.ErrorContains(t, callBool(t, "source", "https://e.com/A.dmg", "app", "A", "sha256", "ab", "signer", "Developer ID Application: A (ABCDE12345)"), "signer is set")
	require.ErrorContains(t, call(t, "darwin", append(with("sha256", "ab"), "signature", "s")...), "not both")
}

func TestAppDefaultsToLabel(t *testing.T) {
	// label "../x" becomes the bundle name when app is omitted, and is refused as one.
	a := &appAction{kind: KindDMG, executor: noExec{}, goos: "darwin"}
	_, err := a.module(context.Background()).Call(nil, nil, []starlark.Tuple{
		{starlark.String("source"), starlark.String("https://e.com/A.dmg")},
		{starlark.String("signer"), starlark.String("Developer ID Application: A (ABCDE12345)")},
		{starlark.String("label"), starlark.String("../x")},
	})
	assert.ErrorContains(t, err, "bundle name")
}

// callBool calls install_mac_dmg with require_signature = False.
func callBool(t *testing.T, kw ...string) error {
	t.Helper()
	var kwargs []starlark.Tuple
	for i := 0; i < len(kw); i += 2 {
		kwargs = append(kwargs, starlark.Tuple{starlark.String(kw[i]), starlark.String(kw[i+1])})
	}
	kwargs = append(kwargs, starlark.Tuple{starlark.String("require_signature"), starlark.False},
		starlark.Tuple{starlark.String("label"), starlark.String("t")})
	a := &appAction{kind: KindDMG, executor: noExec{}, goos: "darwin"}
	_, err := a.module(context.Background()).Call(nil, nil, kwargs)
	return err
}

// docs/functions/install_mac_app.md runs on Linux and Windows too. Its first and
// third examples expect these errors there, so they must come before the
// platform check; the others expect the platform error as an alternative.
func TestOrderOfChecksOffMac(t *testing.T) {
	assert.ErrorContains(t, call(t, "linux", "source", "https://e.com/A.dmg", "sha256", "ab"), "signer must name")
	a := &appAction{kind: KindDMG, executor: noExec{}, goos: "linux"}
	_, err := a.module(context.Background()).Call(nil, nil, []starlark.Tuple{
		{starlark.String("source"), starlark.String("https://e.com/A.dmg")},
		{starlark.String("signer"), starlark.String("Developer ID Application: A (ABCDE12345)")},
		{starlark.String("require_signature"), starlark.False},
		{starlark.String("label"), starlark.String("t")},
	})
	assert.ErrorContains(t, err, "signer is set")
}
