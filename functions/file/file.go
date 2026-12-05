package file

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/discentem/starcm/functions/base"
	"github.com/discentem/starcm/libraries/diffutils"
	"github.com/discentem/starcm/libraries/logging"
	shelllib "github.com/discentem/starcm/libraries/shell"
	"github.com/google/deck"
	"github.com/spf13/afero"
)

type fileAction struct {
	fsys afero.Fs
	// executor runs pkgutil and codesign for file(signer = ...).
	executor shelllib.Executor
	goos     string
	// checkStored verifies source if it names a file in the local store.
	// Nil means no store.
	checkStored func(path string) error
}

var _ base.Action = (*fileAction)(nil)

// Execute creates, copies or deletes the file at path, which must be
// absolute (a leading ~ is expanded).
func (a *fileAction) Execute(inst *base.FunctionInstance) (*base.Result, error) {
	if a.fsys == nil {
		return nil, fmt.Errorf("fsys must be provided to file module")
	}
	filePath, _, err := inst.AbsPath("path")
	if err != nil {
		return nil, err
	}
	action, given := base.Get[string](inst, "action")
	if !given {
		action = "create"
	}
	if action == "delete" {
		return a.runDelete(inst.Label, filePath, inst.WhatIf)
	}
	if inst.Given("source") {
		return a.runCopy(inst, filePath)
	}
	for _, name := range []string{"sha256", "signer"} {
		if inst.Given(name) {
			return nil, fmt.Errorf("file(label=%q): %s needs source", inst.Label, name)
		}
	}

	content, _ := base.Get[string](inst, "content")
	mode, modeGiven := base.Get[int64](inst, "mode")
	if !modeGiven {
		mode = 0644
	}
	createDirs, _ := base.Get[bool](inst, "create_dirs")
	return a.runCreate(inst.Label, filePath, content, os.FileMode(mode).Perm(), modeGiven, createDirs, inst.WhatIf)
}

// runCreate makes filePath hold content. mode is enforced when modeGiven;
// otherwise it's only what a new file is created with.
func (a *fileAction) runCreate(label, filePath, content string, mode os.FileMode, modeGiven, createDirs, whatIf bool) (*base.Result, error) {
	// Ensure directory exists
	dir := filepath.Dir(filePath)
	dirExists := true
	_, err := a.fsys.Stat(dir)
	if err != nil {
		if os.IsNotExist(err) {
			dirExists = false
		} else {
			return nil, fmt.Errorf("failed to stat directory %q: %w", dir, err)
		}
	}

	if !dirExists {
		if !createDirs {
			return nil, fmt.Errorf("directory %q does not exist and create_dirs is false", dir)
		}
		// Create intermediate directories
		if !whatIf {
			if err := a.fsys.MkdirAll(dir, 0755); err != nil {
				return nil, fmt.Errorf("failed to create directories %q: %w", dir, err)
			}
		}
	}

	// Check if file exists with correct content
	fileExists := false
	var existingContent []byte
	var existingMode os.FileMode
	if info, err := a.fsys.Stat(filePath); err == nil {
		fileExists = true
		if info.IsDir() {
			return nil, fmt.Errorf("%q is a directory, not a file", filePath)
		}
		// Read existing content
		data, err := afero.ReadFile(a.fsys, filePath)
		if err != nil {
			return nil, fmt.Errorf("failed to read file %q: %w", filePath, err)
		}
		existingContent = data
		existingMode = info.Mode().Perm()
	} else if !os.IsNotExist(err) {
		return nil, fmt.Errorf("failed to stat file %q: %w", filePath, err)
	}

	// Windows only keeps a read-only bit, so mode can't be compared there.
	enforce := modeGiven && a.goos != "windows"
	sameContent := fileExists && string(existingContent) == content
	wrongMode := enforce && fileExists && existingMode != mode

	if sameContent && !wrongMode {
		msg := fmt.Sprintf("file %q already exists with correct content", filePath)
		return &base.Result{Label: label, Success: true, Message: &msg}, nil
	}

	modeNote := ""
	if wrongMode {
		modeNote = fmt.Sprintf("mode %#o -> %#o", existingMode, mode)
	}

	if sameContent {
		msg := fmt.Sprintf("changed mode of file %q", filePath)
		if whatIf {
			msg = fmt.Sprintf("would change mode of file %q", filePath)
		} else if err := a.fsys.Chmod(filePath, mode); err != nil {
			return nil, fmt.Errorf("failed to change mode of %q: %w", filePath, err)
		}
		return changed(label, msg, modeNote, ""), nil
	}

	diff := diffutils.Unified(existingContent, []byte(content))
	if whatIf {
		verb := "create"
		if fileExists {
			verb = "update"
		}
		return changed(label, fmt.Sprintf("would %s file %q", verb, filePath), modeNote, diff), nil
	}

	// Set the mode before writing, so new content is never readable under
	// looser permissions than asked for. The owner's write bit stays on
	// until the content is in.
	if enforce && fileExists {
		if err := a.fsys.Chmod(filePath, mode|0o200); err != nil {
			return nil, fmt.Errorf("failed to change mode of %q: %w", filePath, err)
		}
	}

	// Write file
	f, err := a.fsys.OpenFile(filePath, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, mode|0o200)
	if err != nil {
		return nil, fmt.Errorf("failed to open file %q for writing: %w", filePath, err)
	}
	defer f.Close()

	n, err := f.WriteString(content)
	if err != nil {
		return nil, fmt.Errorf("failed to write to file %q: %w", filePath, err)
	}

	if n != len(content) {
		return nil, fmt.Errorf("incomplete write to %q: wrote %d bytes out of %d", filePath, n, len(content))
	}

	if err := f.Sync(); err != nil {
		return nil, fmt.Errorf("failed to sync file %q: %w", filePath, err)
	}

	// Also undoes the umask on a new file. A new file without mode keeps what
	// it was created with, apart from the write bit added above.
	if enforce || (!fileExists && mode&0o200 == 0) {
		if err := a.fsys.Chmod(filePath, mode); err != nil {
			return nil, fmt.Errorf("failed to change mode of %q: %w", filePath, err)
		}
	}

	return changed(label, fmt.Sprintf("created file %q", filePath), modeNote, diff), nil
}

// changed is the result of a call that changed something, or under what_if
// would have. It logs msg with whatever else changed, so every run shows its
// diffs without the configuration having to print them.
func changed(label, msg, modeNote, diff string) *base.Result {
	text := msg
	if modeNote != "" {
		text += "\n" + modeNote
	}
	if diff != "" {
		text += "\n" + strings.TrimSuffix(diff, "\n")
	}
	logging.Log(label, deck.V(1), "info", "%s", text)
	return &base.Result{Label: label, Success: true, Changed: true, Message: &msg, Diff: &diff}
}

func (a *fileAction) runDelete(label, filePath string, whatIf bool) (*base.Result, error) {
	// Check if file exists and delete it
	_, err := a.fsys.Stat(filePath)
	if err == nil {
		if whatIf {
			return changed(label, fmt.Sprintf("would delete file %q", filePath), "", ""), nil
		}
		// File exists, delete it
		if err := a.fsys.Remove(filePath); err != nil {
			return nil, fmt.Errorf("failed to delete file %q: %w", filePath, err)
		}
		return changed(label, fmt.Sprintf("deleted file %q", filePath), "", ""), nil
	}

	if !os.IsNotExist(err) {
		return nil, fmt.Errorf("failed to stat file %q: %w", filePath, err)
	}

	// File doesn't exist, nothing to do
	return &base.Result{
		Label:   label,
		Message: func() *string { s := fmt.Sprintf("file %q does not exist", filePath); return &s }(),
		Success: true,
		Changed: false,
	}, nil
}

// fileArgs are file()'s own arguments.
var fileArgs = []base.ArgPair{
	base.Arg[string]("path"),
	base.OptionalArg[string]("content"),
	base.OptionalArg[string]("action"),
	base.OptionalArgAllowNone[int64]("mode"),
	base.OptionalArgAllowNone[bool]("create_dirs"),
	base.OptionalArgAllowNone[string]("source"),
	base.OptionalArgAllowNone[string]("sha256"),
	base.OptionalArgAllowNone[string]("signer"),
	base.OptionalArgAllowNone[bool]("require_notarized"),
}

// Option configures file().
type Option func(*fileAction)

// WithStoreCheck makes file(source = ...) call check on source first, so a
// file from the local store is re-hashed before it's copied.
func WithStoreCheck(check func(path string) error) Option {
	return func(a *fileAction) { a.checkStored = check }
}

// WithExecutor replaces the executor file(signer = ...) runs pkgutil and
// codesign with, for tests.
func WithExecutor(executor shelllib.Executor) Option {
	return func(a *fileAction) { a.executor = executor }
}

// WithGOOS replaces the operating system file() thinks it runs on, for
// tests.
func WithGOOS(goos string) Option {
	return func(a *fileAction) { a.goos = goos }
}

func New(ctx context.Context, fsys afero.Fs, opts ...Option) *base.Module {
	a := &fileAction{
		fsys:     fsys,
		executor: &shelllib.RealExecutor{},
		goos:     runtime.GOOS,
	}
	for _, opt := range opts {
		opt(a)
	}
	return base.NewModule(
		ctx,
		"file",
		fileArgs,
		a,
	)
}
