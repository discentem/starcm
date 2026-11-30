// Package installbin implements install_binary(), which installs a
// command-line tool from a release archive (or a bare file) as a file.
//
// It is the one-call form of download(), extract() and file(source = ...):
// the same Fetcher gets the file, the same extract code unpacks it, and, on
// macOS with a signer, the same signature checks run on the copy that is
// installed. It adds idempotence: with a signer, an installed binary that
// already passes is left alone without fetching anything; with only a pin,
// one whose bytes equal the archive's member is.
package installbin

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"

	"github.com/discentem/starcm/functions/base"
	"github.com/discentem/starcm/functions/download"
	"github.com/discentem/starcm/functions/extract"
	"github.com/discentem/starcm/libraries/fileutils"
	"github.com/discentem/starcm/libraries/macsig"
	shelllib "github.com/discentem/starcm/libraries/shell"
)

type binAction struct {
	executor shelllib.Executor
	fetcher  *download.Fetcher
	goos     string
	// checkStored verifies path if it names a file in the local store.
	checkStored func(path string) error
}

var _ base.Action = (*binAction)(nil)

// signerForm is "Developer ID Application: <name> (<Team ID>)".
var signerForm = regexp.MustCompile(`^Developer ID Application: .+ \([A-Z0-9]{10}\)$`)

func isArchive(name string) bool {
	n := strings.ToLower(name)
	return strings.HasSuffix(n, ".zip") || strings.HasSuffix(n, ".tar.gz") || strings.HasSuffix(n, ".tgz")
}

func (a *binAction) Execute(inst *base.FunctionInstance) (*base.Result, error) {
	label := inst.Label
	errorf := func(format string, args ...any) error {
		return fmt.Errorf("install_binary(label=%q): "+format, append([]any{label}, args...)...)
	}

	source, _ := base.Get[string](inst, "source")
	glob, _ := base.Get[string](inst, "extract")
	sum, _ := base.Get[string](inst, "sha256")
	sum = strings.ToLower(sum)
	sig, _ := base.Get[string](inst, "signature")
	signer, _ := base.Get[string](inst, "signer")
	signer = strings.TrimSpace(signer)
	if sum != "" && sig != "" {
		return nil, errorf("pass sha256 or signature, not both")
	}
	pinned := sum != "" || sig != ""
	// A signer is checked on macOS and is what authenticates the tool. Without
	// one, a pin is the only thing that does, so it can't be left out.
	if signer != "" {
		if !signerForm.MatchString(signer) {
			return nil, errorf("signer must name the certificate with its Team ID, e.g. \"Developer ID Application: Example Corp (ABCDE12345)\", not %q", signer)
		}
		if a.goos != "darwin" {
			return nil, errorf("signer only works on macOS; elsewhere pin the download with sha256")
		}
	} else if !pinned {
		return nil, errorf("pass sha256 or signature to pin the download, or signer (macOS) to check its code signature")
	}
	requireNotarized := false
	if v, ok := base.Get[bool](inst, "require_notarized"); ok {
		requireNotarized = v
	}
	if requireNotarized && signer == "" {
		return nil, errorf("require_notarized needs a signer")
	}
	mode := os.FileMode(0o755)
	if m, ok := base.Get[int64](inst, "mode"); ok {
		mode = os.FileMode(m) & os.ModePerm
	}
	dest, _, err := inst.AbsPath("install_as")
	if err != nil {
		return nil, err
	}

	src, err := a.fetcher.ParseSource(source)
	if err != nil {
		return nil, errorf("%w", err)
	}
	if sig != "" && src.Local != "" {
		return nil, errorf("signature pins a download; for a file:// source use sha256")
	}
	archive := isArchive(src.Name())
	if archive && glob == "" {
		return nil, errorf("%s is an archive: say which file to extract with extract = \"...\", a name or glob such as \"**/tool\"", src.Name())
	}
	if !archive && glob != "" {
		return nil, errorf("extract is for archives (.zip, .tar.gz, .tgz); %s isn't one", src.Name())
	}

	// check says whether the file at p is acceptable: signed by the signer.
	// With no signer there is nothing to read, so it is always acceptable.
	check := func(p string) (*macsig.Signature, error) {
		if signer == "" {
			return nil, nil
		}
		s, err := macsig.New(a.executor).ReadCode(p)
		if err == nil {
			err = s.Check(signer, requireNotarized)
		}
		return s, err
	}
	installedOK := func() (string, bool) {
		if _, err := os.Stat(dest); err != nil {
			return "not installed", false
		}
		if signer == "" {
			return "", false
		}
		s, err := check(dest)
		if err != nil {
			return err.Error(), false
		}
		return fmt.Sprintf("signed by %q", s.Chain[0].Name), true
	}

	// With a signer, a binary that already passes is final: fetch nothing.
	why := "not installed"
	if signer != "" {
		if detail, ok := installedOK(); ok {
			msg := fmt.Sprintf("%s is already installed, %s", dest, detail)
			return &base.Result{Label: label, Success: true, Message: &msg}, nil
		} else {
			why = detail
		}
		if inst.WhatIf {
			msg := fmt.Sprintf("would install %s from %s (%s)", dest, source, why)
			return &base.Result{Label: label, Success: true, Changed: true, Message: &msg}, nil
		}
	}

	work, err := os.MkdirTemp("", "starcm-binary-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(work)

	// 1. Get it: through the Fetcher for a remote source, a private copy of a
	// local one.
	fetched := filepath.Join(work, "download-"+src.Name())
	req := download.Request{Function: "install_binary", Label: label, SHA256: sum, Signature: sig}
	if _, err := a.fetcher.Obtain(inst.Ctx, src, req, a.checkStored, fetched); err != nil {
		return nil, err
	}

	// 2. Unpack with extract's own code, or take the file itself.
	staged := fetched
	if archive {
		res, err := extract.Archive(inst.Ctx, extract.Request{
			Archive: fetched, Dest: filepath.Join(work, "unpacked"), Find: glob,
		})
		if err != nil {
			return nil, errorf("%w", err)
		}
		staged = res.Paths[0]
	}

	// With only a pin, "already installed" means the bytes already match.
	if signer == "" {
		same, err := sameContent(staged, dest)
		if err != nil {
			return nil, errorf("%w", err)
		}
		if same && modeMatches(dest, mode) {
			msg := fmt.Sprintf("%s is already installed", dest)
			return &base.Result{Label: label, Success: true, Message: &msg}, nil
		}
		if _, err := os.Stat(dest); err == nil {
			why = "contents differ from the download"
		}
		if inst.WhatIf {
			msg := fmt.Sprintf("would install %s from %s (%s)", dest, source, why)
			return &base.Result{Label: label, Success: true, Changed: true, Message: &msg}, nil
		}
	}

	// 3. Verify what was unpacked, then copy it next to dest and verify the
	// copy that gets installed.
	s, err := check(staged)
	if err != nil {
		return nil, errorf("%s: %w", source, err)
	}
	if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
		return nil, errorf("%w", err)
	}
	fresh := filepath.Join(filepath.Dir(dest), ".starcm-new-"+filepath.Base(dest))
	os.Remove(fresh)
	if _, err := fileutils.CopyNew(staged, fresh, mode); err != nil {
		os.Remove(fresh)
		return nil, errorf("%w", err)
	}
	if err := os.Chmod(fresh, mode); err != nil && runtime.GOOS != "windows" {
		os.Remove(fresh)
		return nil, errorf("%w", err)
	}
	if _, err := check(fresh); err != nil {
		os.Remove(fresh)
		return nil, errorf("the copy for %s does not match signer %q", dest, signer)
	}
	// 4. Rename into place, so a failure leaves the previous binary.
	if err := os.Rename(fresh, dest); err != nil {
		os.Remove(fresh)
		return nil, errorf("%w", err)
	}

	if s == nil {
		msg := fmt.Sprintf("installed %s (was: %s)", dest, why)
		return &base.Result{Label: label, Success: true, Changed: true, Message: &msg}, nil
	}
	msg := fmt.Sprintf("installed %s, signed by %q (notarized: %t; was: %s)", dest, s.Chain[0].Name, s.Notarized, why)
	return &base.Result{Label: label, Success: true, Changed: true, Message: &msg, Return: s.Value()}, nil
}

// sameContent reports whether the files hold the same bytes. A missing b is
// not an error, just different.
func sameContent(a, b string) (bool, error) {
	if _, err := os.Stat(b); err != nil {
		return false, nil
	}
	x, err := os.ReadFile(a)
	if err != nil {
		return false, err
	}
	y, err := os.ReadFile(b)
	if err != nil {
		return false, nil
	}
	return string(x) == string(y), nil
}

// modeMatches reports whether path has mode's permission bits. Windows only
// keeps a read-only bit, so nothing is compared there. This is about the real
// filesystem, so it asks the real OS, not the platform a test pretends to be.
func modeMatches(path string, mode os.FileMode) bool {
	if runtime.GOOS == "windows" {
		return true
	}
	info, err := os.Stat(path)
	return err == nil && info.Mode().Perm() == mode
}

var binArgs = []base.ArgPair{
	base.Arg[string]("source"),
	base.Arg[string]("install_as"),
	base.OptionalArg[string]("extract"),
	base.OptionalArg[string]("sha256"),
	base.OptionalArg[string]("signature"),
	base.OptionalArg[string]("signer"),
	base.OptionalArgAllowNone[bool]("require_notarized"),
	base.OptionalArgAllowNone[int64]("mode"),
}

// Option configures install_binary().
type Option func(*binAction)

// WithStoreCheck makes install_binary() re-hash a file from the local store
// before using it.
func WithStoreCheck(check func(path string) error) Option {
	return func(a *binAction) { a.checkStored = check }
}

// WithGOOS replaces the operating system install_binary() thinks it runs on,
// for tests.
func WithGOOS(goos string) Option { return func(a *binAction) { a.goos = goos } }

// New returns the install_binary() builtin.
//
//	install_binary(
//	    "https://github.com/jj-vcs/jj/releases/download/v0.47.1/jj-v0.47.1-aarch64-apple-darwin.tar.gz",
//	    extract = "**/jj", sha256 = "5012...", install_as = "~/.local/bin/jj", label = "jj",
//	)
func New(ctx context.Context, f *download.Fetcher, executor shelllib.Executor, opts ...Option) *base.Module {
	a := &binAction{executor: executor, fetcher: f, goos: runtime.GOOS}
	for _, opt := range opts {
		opt(a)
	}
	return base.NewModule(ctx, "install_binary", binArgs, a)
}
