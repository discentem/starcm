// Package macapp implements install_app(), which installs a macOS .app
// bundle from a vendor's .dmg or .zip, but only if it's signed, through
// Apple, by the developer certificate the configuration names.
//
// install_app is idempotent on that signature: if the installed copy already
// passes the same checks, nothing is fetched or changed. A missing, modified
// or differently signed copy is replaced.
package macapp

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"

	"github.com/discentem/starcm/functions/base"
	"github.com/discentem/starcm/functions/download"
	"github.com/discentem/starcm/libraries/fileutils"
	"github.com/discentem/starcm/libraries/httpclient"
	"github.com/discentem/starcm/libraries/macarchive"
	"github.com/discentem/starcm/libraries/macsig"
	shelllib "github.com/discentem/starcm/libraries/shell"
)

type appAction struct {
	executor shelllib.Executor
	fetcher  *download.Fetcher
	goos     string
	client   *http.Client
	// checkStored verifies path if it names a file in the local store.
	checkStored func(path string) error
}

var _ base.Action = (*appAction)(nil)

func (a *appAction) Execute(inst *base.FunctionInstance) (*base.Result, error) {
	label := inst.Label
	errorf := func(format string, args ...any) error {
		return fmt.Errorf("install_app(label=%q): "+format, append([]any{label}, args...)...)
	}

	rawURL, _ := base.Get[string](inst, "url")
	app, _ := base.Get[string](inst, "app")
	if app == "" {
		app = label // the label names the bundle unless app says otherwise
	}
	app = strings.TrimSuffix(strings.TrimSpace(app), ".app")
	if app == "" || strings.ContainsAny(app, `/\`) || strings.HasPrefix(app, ".") {
		return nil, errorf("app must be a bundle name such as \"Ghostty\", not %q", app)
	}
	signer, _ := base.Get[string](inst, "signer")
	// The code signature is checked unless the configuration opts out with
	// require_signature = False. Leaving signer out is not an opt-out.
	requireSig := true
	if v, ok := base.Get[bool](inst, "require_signature"); ok {
		requireSig = v
	}
	signer = strings.TrimSpace(signer)
	if requireSig && !signerForm.MatchString(signer) {
		return nil, errorf("signer must name the certificate with its Team ID, e.g. \"Developer ID Application: Example Corp (ABCDE12345)\", not %q; to install unsigned software, pass require_signature = False and pin it with sha256", signer)
	}
	if !requireSig && signer != "" {
		return nil, errorf("signer is set but require_signature is False")
	}
	sum, _ := base.Get[string](inst, "sha256")
	sum = strings.ToLower(sum)
	sig, _ := base.Get[string](inst, "signature")
	if sum != "" && sig != "" {
		return nil, errorf("pass sha256 or signature, not both")
	}
	// Notarization is optional: reported always, enforced only on request.
	requireNotarized := false
	if v, ok := base.Get[bool](inst, "require_notarized"); ok {
		requireNotarized = v
	}
	if a.goos != "darwin" {
		return nil, errorf("install_app() only works on macOS")
	}
	dest := "/Applications"
	if d, given, err := inst.AbsPath("dest"); err != nil {
		return nil, err
	} else if given {
		dest = d
	}
	u, err := url.Parse(rawURL)
	if err != nil || (u.Scheme != "https" && u.Scheme != "s3") {
		return nil, errorf("url must be https (or s3), not %q", rawURL)
	}
	pinned := sum != "" || sig != ""
	if !requireSig && !pinned {
		return nil, errorf("with require_signature = False, pass sha256 or signature so something is verified")
	}
	// check says whether the app at path passes: its code signature when
	// verifying, otherwise nothing beyond what the pin already proved.
	check := func(path string) (*macsig.Signature, error) {
		if !requireSig {
			return nil, nil
		}
		s, err := macsig.New(a.executor).ReadCode(path)
		if err == nil {
			err = s.Check(signer, requireNotarized)
		}
		return s, err
	}

	installed := filepath.Join(dest, app+".app")

	// Idempotence: keyed on the installed copy's signature, not on the file
	// existing. Anything that fails the check, for any reason, is replaced.
	why := "not installed"
	if _, err := os.Stat(installed); err == nil {
		s, err := check(installed)
		switch {
		case err != nil:
			why = err.Error()
		case s == nil:
			// Unsigned, pinned install: nothing to check, so being there is "installed".
			msg := fmt.Sprintf("%s is already installed (signature not verified)", installed)
			return &base.Result{Label: label, Success: true, Message: &msg}, nil
		default:
			msg := fmt.Sprintf("%s is already installed, signed by %q (notarized: %t)", installed, s.Chain[0].Name, s.Notarized)
			return &base.Result{Label: label, Success: true, Message: &msg, Return: s.Value()}, nil
		}
	}

	if inst.WhatIf {
		msg := fmt.Sprintf("would install %s from %s (%s)", installed, rawURL, why)
		return &base.Result{Label: label, Success: true, Changed: true, Message: &msg}, nil
	}

	work, err := os.MkdirTemp("", "starcm-app-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(work)

	// 1. Fetch. Pinned downloads go through the store; floating ones are
	// fetched over https here, and the signature is the only trust anchor.
	archive := filepath.Join(work, "download")
	if pinned {
		remote, err := download.ParseRemote(rawURL, sig, "", "")
		if err != nil {
			return nil, errorf("%v", err)
		}
		got, err := a.fetcher.FetchRemote(inst.Ctx, remote, download.Request{
			Function: "install_app", Label: label, FileName: remote.Name, SHA256: sum,
		})
		if err != nil {
			return nil, err
		}
		if a.checkStored != nil {
			if err := a.checkStored(got.Path); err != nil {
				return nil, errorf("%w", err)
			}
		}
		// A private copy, so what is checked is what is installed.
		if _, err := fileutils.CopyNew(got.Path, archive, 0o600); err != nil {
			return nil, errorf("%w", err)
		}
	} else if err := httpclient.Download(inst.Ctx, a.client, rawURL, archive); err != nil {
		return nil, errorf("%w", err)
	}

	// 2. Unpack to a private staging directory.
	stage := filepath.Join(work, "stage")
	if err := os.Mkdir(stage, 0o700); err != nil {
		return nil, err
	}
	unpacker := macarchive.Unpacker{Executor: a.executor}
	staged, err := unpacker.ExtractApp(archive, app, work, stage)
	if err != nil {
		return nil, errorf("%w", err)
	}

	// 3. Verify the staged copy BEFORE touching dest.
	s, err := check(staged)
	if err != nil {
		return nil, errorf("%s: %w", rawURL, err)
	}

	// 4. Copy next to the final path (same volume), then swap with renames,
	// so a failure leaves the old app in place.
	fresh := filepath.Join(dest, ".starcm-new-"+app+".app")
	old := filepath.Join(dest, ".starcm-old-"+app+".app")
	os.RemoveAll(fresh)
	os.RemoveAll(old)
	if err := unpacker.Ditto(staged, fresh); err != nil {
		os.RemoveAll(fresh)
		return nil, errorf("%w", err)
	}
	if _, err := check(fresh); err != nil {
		os.RemoveAll(fresh)
		return nil, errorf("the copy in %s does not match signer %q", dest, signer)
	}
	if err := fileutils.SwapDir(fresh, installed, old); err != nil {
		os.RemoveAll(fresh)
		return nil, errorf("%w", err)
	}

	if s == nil {
		msg := fmt.Sprintf("installed %s (signature not verified; was: %s)", installed, why)
		return &base.Result{Label: label, Success: true, Changed: true, Message: &msg}, nil
	}
	msg := fmt.Sprintf("installed %s, signed by %q (notarized: %t; was: %s)", installed, s.Chain[0].Name, s.Notarized, why)
	return &base.Result{Label: label, Success: true, Changed: true, Message: &msg, Return: s.Value()}, nil
}

// signerForm is "Developer ID Application: <name> (<Team ID>)".
var signerForm = regexp.MustCompile(`^Developer ID Application: .+ \([A-Z0-9]{10}\)$`)

// appArgs are install_app()'s own arguments.
var appArgs = []base.ArgPair{
	base.Arg[string]("url"),
	base.OptionalArg[string]("app"),
	base.OptionalArg[string]("signer"),
	base.OptionalArgAllowNone[bool]("require_signature"),
	base.OptionalArg[string]("sha256"),
	base.OptionalArg[string]("signature"),
	base.OptionalArgAllowNone[bool]("require_notarized"),
	base.OptionalArg[string]("dest"),
}

// Option configures install_app().
type Option func(*appAction)

// WithStoreCheck makes install_app() re-hash a package from the local store
// before using it.
func WithStoreCheck(check func(path string) error) Option {
	return func(a *appAction) { a.checkStored = check }
}

// WithGOOS replaces the operating system install_app() thinks it runs on,
// for tests.
func WithGOOS(goos string) Option { return func(a *appAction) { a.goos = goos } }

// WithHTTPClient replaces the client floating downloads use, for tests.
// The default is httpclient.Shared().
func WithHTTPClient(c *http.Client) Option { return func(a *appAction) { a.client = c } }

// New returns the install_app() builtin.
//
//	install_app(
//	    "https://release.files.ghostty.org/1.4.0/Ghostty.dmg",
//	    label  = "Ghostty",           // also the bundle name: /Applications/Ghostty.app
//	    signer = "Developer ID Application: Mitchell Hashimoto (24VZTF6M5V)",
//	    sha256 = "3a02...",            # optional: pin one build
//	)
func New(ctx context.Context, f *download.Fetcher, executor shelllib.Executor, opts ...Option) *base.Module {
	a := &appAction{executor: executor, fetcher: f, goos: runtime.GOOS, client: httpclient.Shared()}
	for _, opt := range opts {
		opt(a)
	}
	return base.NewModule(ctx, "install_app", appArgs, a)
}
