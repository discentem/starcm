// Package macapp implements install_mac_app(), install_mac_dmg() and
// install_mac_zip(), which install a macOS .app bundle only if it's signed,
// through Apple, by the developer certificate the configuration names.
//
// All three are one implementation that differs in where the app comes from:
//
//	install_mac_app(source)  a local .app, file:///path/Thing.app
//	install_mac_dmg(source)  a disk image, https://... or file:///path/Thing.dmg
//	install_mac_zip(source)  a zip archive, https://... or file:///path/Thing.zip
//
// They are idempotent on the signature: if the installed copy already passes
// the same checks, nothing is fetched or changed. A missing, modified or
// differently signed copy is replaced.
package macapp

import (
	"context"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"

	"github.com/discentem/starcm/functions/base"
	"github.com/discentem/starcm/functions/download"
	"github.com/discentem/starcm/libraries/fileutils"
	"github.com/discentem/starcm/libraries/macarchive"
	"github.com/discentem/starcm/libraries/macsig"
	shelllib "github.com/discentem/starcm/libraries/shell"
)

// Kind is what the source is: a bundle, a disk image or a zip.
type Kind string

const (
	KindApp Kind = "app"
	KindDMG Kind = "dmg"
	KindZip Kind = "zip"
)

func (k Kind) funcName() string { return "install_mac_" + string(k) }

type appAction struct {
	kind     Kind
	executor shelllib.Executor
	fetcher  *download.Fetcher
	goos     string
	// checkStored verifies path if it names a file in the local store.
	checkStored func(path string) error
}

var _ base.Action = (*appAction)(nil)

// signerForm is "Developer ID Application: <name> (<Team ID>)".
var signerForm = regexp.MustCompile(`^Developer ID Application: .+ \([A-Z0-9]{10}\)$`)

func (a *appAction) Execute(inst *base.FunctionInstance) (*base.Result, error) {
	label := inst.Label
	fn := a.kind.funcName()
	errorf := func(format string, args ...any) error {
		return fmt.Errorf("%s(label=%q): "+format, append([]any{fn, label}, args...)...)
	}

	// install_mac_app declares fewer arguments than the archive functions.
	str := func(name string) string {
		if a.kind == KindApp && (name == "sha256" || name == "signature" || name == "app") {
			return ""
		}
		v, _ := base.Get[string](inst, name)
		return v
	}
	source, signer := str("source"), str("signer")
	sum := strings.ToLower(str("sha256"))
	sig := str("signature")
	if sum != "" && sig != "" {
		return nil, errorf("pass sha256 or signature, not both")
	}

	// The code signature is checked unless the configuration opts out with
	// require_signature = False. Leaving signer out is not an opt-out.
	requireSig := true
	if a.kind != KindApp {
		if v, ok := base.Get[bool](inst, "require_signature"); ok {
			requireSig = v
		}
	}
	signer = strings.TrimSpace(signer)
	if requireSig && !signerForm.MatchString(signer) {
		return nil, errorf("signer must name the certificate with its Team ID, e.g. \"Developer ID Application: Example Corp (ABCDE12345)\", not %q; to install unsigned software, pass require_signature = False and pin it with sha256", signer)
	}
	if !requireSig && signer != "" {
		return nil, errorf("signer is set but require_signature is False")
	}
	// Notarization is optional: reported always, enforced only on request.
	requireNotarized := false
	if v, ok := base.Get[bool](inst, "require_notarized"); ok {
		requireNotarized = v
	}
	if a.goos != "darwin" {
		return nil, errorf("%s() only works on macOS", fn)
	}
	dest := "/Applications"
	if d, given, err := inst.AbsPath("dest"); err != nil {
		return nil, err
	} else if given {
		dest = d
	}

	src, err := a.parseSource(source)
	if err != nil {
		return nil, errorf("%w", err)
	}
	app := ""
	if a.kind == KindApp {
		if src.local == "" || !strings.HasSuffix(src.local, ".app") {
			return nil, errorf("source must be a file:///path/to/Name.app, not %q", source)
		}
		app = strings.TrimSuffix(filepath.Base(src.local), ".app")
	} else {
		app = str("app")
		if app == "" {
			app = label // the label names the bundle unless app says otherwise
		}
		app = strings.TrimSuffix(strings.TrimSpace(app), ".app")
	}
	if app == "" || strings.ContainsAny(app, `/\`) || strings.HasPrefix(app, ".") {
		return nil, errorf("app must be a bundle name such as \"Ghostty\", not %q", app)
	}
	pinned := sum != "" || sig != ""
	if !requireSig && !pinned {
		return nil, errorf("with require_signature = False, pass sha256 or signature so something is verified")
	}
	if sig != "" && src.local != "" {
		return nil, errorf("signature pins a download; for a file:// source use sha256")
	}

	installed := filepath.Join(dest, app+".app")

	// check says whether the app at path passes: its code signature when
	// required, otherwise nothing beyond what the pin already proved.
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
		msg := fmt.Sprintf("would install %s from %s (%s)", installed, source, why)
		return &base.Result{Label: label, Success: true, Changed: true, Message: &msg}, nil
	}

	work, err := os.MkdirTemp("", "starcm-app-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(work)
	stage := filepath.Join(work, "stage")
	if err := os.Mkdir(stage, 0o700); err != nil {
		return nil, err
	}
	unpacker := macarchive.Unpacker{Executor: a.executor}

	// 1-2. Get the bundle into a private staging directory.
	var staged string
	if a.kind == KindApp {
		staged = filepath.Join(stage, app+".app")
		if err := unpacker.Ditto(src.local, staged); err != nil {
			return nil, errorf("%w", err)
		}
	} else {
		archive, err := a.obtain(inst, src, source, label, sum, sig, work)
		if err != nil {
			return nil, err
		}
		format, err := macarchive.Sniff(archive)
		if err != nil {
			return nil, errorf("%w", err)
		}
		if (a.kind == KindDMG && format != macarchive.DiskImg) || (a.kind == KindZip && format != macarchive.Zip) {
			return nil, errorf("%s is not a %s (it looks like a %s); use install_mac_%s", source, a.kind, format, format)
		}
		if staged, err = unpacker.ExtractApp(archive, app, work, stage); err != nil {
			return nil, errorf("%w", err)
		}
	}

	// 3. Verify the staged copy BEFORE touching dest.
	s, err := check(staged)
	if err != nil {
		return nil, errorf("%s: %w", source, err)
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

// source is where an app comes from: a local path (from file://) or a remote
// URL (https, s3, or http under --allow-insecure-http).
type source struct {
	local string // set for file://
	url   string // set for remote
}

// parseSource reads install_mac_*()'s first argument.
func (a *appAction) parseSource(raw string) (source, error) {
	u, err := url.Parse(raw)
	if err != nil || raw == "" {
		return source{}, fmt.Errorf("source must be an https:// address or a file:// path, not %q", raw)
	}
	switch {
	case u.Scheme == "file":
		path := filePath(u)
		if u.Host != "" || !filepath.IsAbs(path) {
			return source{}, fmt.Errorf("a file:// source needs an absolute path, like file:///Users/me/Thing.dmg, not %q", raw)
		}
		if _, err := os.Stat(path); err != nil {
			return source{}, err
		}
		return source{local: filepath.Clean(path)}, nil
	case u.Scheme == "https" || u.Scheme == "s3":
		return source{url: raw}, nil
	case u.Scheme == "http" && a.fetcher.AllowsInsecureHTTP():
		return source{url: raw}, nil
	}
	return source{}, fmt.Errorf("source must be an https:// address or a file:// path, not %q; http is refused unless starcm runs with --allow-insecure-http", raw)
}

// filePath is the local path a file:// URL names. On Windows file:///C:/x
// parses as /C:/x, so the leading slash goes.
func filePath(u *url.URL) string {
	p := u.Path
	if runtime.GOOS == "windows" && len(p) > 2 && p[0] == '/' && p[2] == ':' {
		p = p[1:]
	}
	return filepath.FromSlash(p)
}

// obtain puts the archive in a private file under work and returns its path.
// Remote sources go through the download Fetcher, the same machinery as
// download(): the shared HTTP client, progress output and local store. A
// pinned one is checked against its sha256 or signature; a floating one is
// stored under its own hash and the code signature is the only trust anchor.
func (a *appAction) obtain(inst *base.FunctionInstance, src source, rawSource, label, sum, sig, work string) (string, error) {
	fn := a.kind.funcName()
	errorf := func(format string, args ...any) error {
		return fmt.Errorf("%s(label=%q): "+format, append([]any{fn, label}, args...)...)
	}
	archive := filepath.Join(work, "download")
	from := src.local
	if src.local == "" {
		req := download.Request{Function: fn, Label: label, SHA256: sum}
		var got download.Fetched
		var err error
		if sum != "" || sig != "" {
			remote, err := download.ParseRemote(rawSource, sig, "", "")
			if err != nil {
				return "", errorf("%v", err)
			}
			req.FileName = remote.Name
			if got, err = a.fetcher.FetchRemote(inst.Ctx, remote, req); err != nil {
				return "", err
			}
		} else if got, err = a.fetcher.FetchUnpinned(inst.Ctx, rawSource, req); err != nil {
			return "", err
		}
		if a.checkStored != nil {
			if err := a.checkStored(got.Path); err != nil {
				return "", errorf("%w", err)
			}
		}
		from = got.Path
	}
	// A private copy, so what is checked is what is installed.
	got, err := fileutils.CopyNew(from, archive, 0o600)
	if err != nil {
		return "", errorf("%w", err)
	}
	if src.local != "" && sum != "" && got != sum {
		return "", errorf("%s has sha256 %s, not the expected %s", rawSource, got, sum)
	}
	return archive, nil
}

// archiveArgs are install_mac_dmg()'s and install_mac_zip()'s arguments.
var archiveArgs = []base.ArgPair{
	base.Arg[string]("source"),
	base.OptionalArg[string]("app"),
	base.OptionalArg[string]("signer"),
	base.OptionalArgAllowNone[bool]("require_signature"),
	base.OptionalArg[string]("sha256"),
	base.OptionalArg[string]("signature"),
	base.OptionalArgAllowNone[bool]("require_notarized"),
	base.OptionalArg[string]("dest"),
}

// bundleArgs are install_mac_app()'s: a bundle can't be pinned by hash or
// opt out of the signature, since nothing else would verify it.
var bundleArgs = []base.ArgPair{
	base.Arg[string]("source"),
	base.OptionalArg[string]("signer"),
	base.OptionalArgAllowNone[bool]("require_notarized"),
	base.OptionalArg[string]("dest"),
}

// Option configures the install functions.
type Option func(*appAction)

// WithStoreCheck makes them re-hash a file from the local store before
// using it.
func WithStoreCheck(check func(path string) error) Option {
	return func(a *appAction) { a.checkStored = check }
}

// WithGOOS replaces the operating system they think they run on, for tests.
func WithGOOS(goos string) Option { return func(a *appAction) { a.goos = goos } }

func newAction(kind Kind, f *download.Fetcher, executor shelllib.Executor, opts []Option) *appAction {
	a := &appAction{kind: kind, executor: executor, fetcher: f, goos: runtime.GOOS}
	for _, opt := range opts {
		opt(a)
	}
	return a
}

func (a *appAction) module(ctx context.Context) *base.Module {
	args := archiveArgs
	if a.kind == KindApp {
		args = bundleArgs
	}
	return base.NewModule(ctx, a.kind.funcName(), args, a)
}

// NewApp returns install_mac_app(), which installs a local .app.
//
//	install_mac_app(
//	    "file:///Users/me/Downloads/Hello.app",
//	    signer = "Developer ID Application: Example Corp (ABCDE12345)",
//	    label  = "Hello",
//	)
func NewApp(ctx context.Context, f *download.Fetcher, executor shelllib.Executor, opts ...Option) *base.Module {
	return newAction(KindApp, f, executor, opts).module(ctx)
}

// NewDMG returns install_mac_dmg(), which installs the .app inside a disk
// image fetched from an https:// address or read from a file:// path.
//
//	install_mac_dmg(
//	    "https://release.files.ghostty.org/1.4.0/Ghostty.dmg",
//	    sha256 = "3a02...",            # optional: pin one build
//	    signer = "Developer ID Application: Mitchell Hashimoto (24VZTF6M5V)",
//	    label  = "Ghostty",
//	)
func NewDMG(ctx context.Context, f *download.Fetcher, executor shelllib.Executor, opts ...Option) *base.Module {
	return newAction(KindDMG, f, executor, opts).module(ctx)
}

// NewZip returns install_mac_zip(), which is install_mac_dmg() for a zip.
func NewZip(ctx context.Context, f *download.Fetcher, executor shelllib.Executor, opts ...Option) *base.Module {
	return newAction(KindZip, f, executor, opts).module(ctx)
}
