package checkmacsig

import (
	"context"
	"os"
	"runtime"
	"strings"

	"github.com/discentem/starcm/functions/base"
	"github.com/discentem/starcm/libraries/macsig"
	shelllib "github.com/discentem/starcm/libraries/shell"
	"go.starlark.net/starlark"
)

type isSignedByAction struct {
	executor shelllib.Executor
	goos     string
}

func (a *isSignedByAction) run(inst *base.FunctionInstance) (starlark.Value, error) {
	signer, _ := base.Get[string](inst, "signer")
	if strings.TrimSpace(signer) == "" {
		return nil, inst.Errorf("signer must name the certificate, e.g. \"Developer ID Application: Example Corp (ABCDE12345)\"")
	}
	requireNotarized := false
	if v, ok := base.Get[bool](inst, "require_notarized"); ok {
		requireNotarized = v
	}
	if a.goos != "darwin" {
		return nil, inst.Errorf("is_signed_by() only works on macOS")
	}
	path, _, err := inst.AbsPath("path")
	if err != nil {
		return nil, err
	}
	// Anything short of a pass is False: a missing file, unsigned or modified
	// code, another signer, an app Apple hasn't notarized when that's required.
	if _, err := os.Stat(path); err != nil {
		return starlark.False, nil
	}
	sig, err := macsig.New(a.executor).ReadCode(path)
	if err != nil {
		return starlark.False, nil
	}
	return starlark.Bool(sig.Check(strings.TrimSpace(signer), requireNotarized) == nil), nil
}

var isSignedByArgs = []base.ArgPair{
	base.Arg[string]("path"),
	base.Arg[string]("signer"),
	base.OptionalArgAllowNone[bool]("require_notarized"),
}

// NewIsSignedBy returns is_signed_by(), a query that is True only when the
// app or binary at path exists and passes every check check_mac_signature
// makes, and False for anything else. It never stops the run for a failed
// check, so it can drive not_if:
//
//	download(..., not_if = is_signed_by("/Applications/Ghostty.app", signer))
func NewIsSignedBy(ctx context.Context, executor shelllib.Executor) *base.Query {
	a := &isSignedByAction{executor: executor, goos: runtime.GOOS}
	return base.NewQuery(ctx, "is_signed_by", isSignedByArgs, a.run)
}
