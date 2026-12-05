package file

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/discentem/starcm/functions/base"
	"github.com/discentem/starcm/libraries/diffutils"
	"github.com/discentem/starcm/libraries/fileutils"
	"github.com/discentem/starcm/libraries/macsig"
	starcmsha256 "github.com/discentem/starcm/libraries/sha256"
	"github.com/spf13/afero"
	"go.starlark.net/starlark"
	"go.starlark.net/starlarkstruct"
)

var sha256Hex = regexp.MustCompile(`^[0-9a-f]{64}$`)

// runCopy makes path a copy of source. The copy is written to a private
// directory next to path, checked there (sha256, then signature), and only
// then renamed into place, so what lands at path is exactly what was
// checked. It works on the real filesystem, since pkgutil and codesign need
// real files.
func (a *fileAction) runCopy(inst *base.FunctionInstance, dst string) (*base.Result, error) {
	label := inst.Label
	fail := func(format string, args ...any) error {
		return fmt.Errorf("file(label=%q): %s", label, fmt.Sprintf(format, args...))
	}
	if inst.Given("content") {
		return nil, fail("give content or source, not both")
	}
	src, _, err := inst.AbsPath("source")
	if err != nil {
		return nil, err
	}
	want, _ := base.Get[string](inst, "sha256")
	if want = strings.ToLower(strings.TrimSpace(want)); want != "" && !sha256Hex.MatchString(want) {
		return nil, fail("sha256 %q is not 64 hex characters", want)
	}
	signer, _ := base.Get[string](inst, "signer")
	signer = strings.TrimSpace(signer)
	requireNotarized := true
	if v, ok := base.Get[bool](inst, "require_notarized"); ok {
		requireNotarized = v
	}
	createDirs, _ := base.Get[bool](inst, "create_dirs")
	if signer != "" && a.goos != "darwin" {
		return nil, fail("signer only works on macOS")
	}

	if a.checkStored != nil {
		if err := a.checkStored(src); err != nil {
			return nil, fail("%v", err)
		}
	}
	srcInfo, err := os.Stat(src)
	if err != nil {
		return nil, fail("%v", err)
	}
	if !srcInfo.Mode().IsRegular() {
		return nil, fail("source %q is not a regular file", src)
	}
	// mode defaults to the source's permissions, so executables stay
	// executable.
	mode := srcInfo.Mode().Perm()
	if m, ok := base.Get[int64](inst, "mode"); ok {
		mode = os.FileMode(m).Perm()
	}

	dir := filepath.Dir(dst)
	// The copy is staged next to dst. Under what_if nothing is made there, so
	// it goes to the temporary directory instead.
	stageIn := dir
	if inst.WhatIf {
		stageIn = ""
	}
	if _, err := os.Stat(dir); errors.Is(err, os.ErrNotExist) {
		if !createDirs {
			return nil, fmt.Errorf("directory %q does not exist and create_dirs is false", dir)
		}
		if !inst.WhatIf {
			if err := os.MkdirAll(dir, 0o755); err != nil {
				return nil, fmt.Errorf("failed to create directories %q: %w", dir, err)
			}
		}
	} else if err != nil {
		return nil, fmt.Errorf("failed to stat directory %q: %w", dir, err)
	}

	// MkdirTemp creates the directory 0700, so only this user can touch the
	// copy. It's next to dst so the rename below stays on one filesystem.
	tmp, err := os.MkdirTemp(stageIn, ".starcm-file-")
	if err != nil {
		return nil, fail("%v", err)
	}
	defer os.RemoveAll(tmp)
	staged := filepath.Join(tmp, filepath.Base(dst))
	sum, err := fileutils.CopyNew(src, staged, 0o600)
	if err != nil {
		return nil, fail("%v", err)
	}
	if want != "" && sum != want {
		return nil, fail("%s has sha256 %s, not the expected %s", src, sum, want)
	}

	var value starlark.Value = starlark.None
	if signer != "" {
		kind, err := macsig.ResolveKind(src, macsig.KindAuto)
		if err != nil {
			return nil, err
		}
		sig, err := macsig.New(a.executor).Read(staged, kind)
		if err != nil {
			return nil, fail("%s: %v", src, err)
		}
		if err := sig.Check(signer, requireNotarized); err != nil {
			return nil, fail("%s: %v", src, err)
		}
		fields := sig.Fields()
		fields["sha256"] = starlark.String(sum)
		fields["kind"] = starlark.String(kind)
		value = starlarkstruct.FromStringDict(starlark.String("mac_signature"), fields)
	}

	modeNote := ""
	if info, err := os.Lstat(dst); err == nil {
		if info.IsDir() {
			return nil, fmt.Errorf("%q is a directory, not a file", dst)
		}
		// Windows only keeps a read-only bit, so mode can't be compared there.
		sameMode := a.goos == "windows" || info.Mode().Perm() == mode
		if !sameMode {
			modeNote = fmt.Sprintf("mode %#o -> %#o", info.Mode().Perm(), mode)
		}
		if info.Mode().IsRegular() && sameMode {
			if have, err := starcmsha256.File(afero.NewOsFs(), dst); err == nil && have == sum {
				msg := fmt.Sprintf("file %q already matches %q", dst, src)
				return &base.Result{Label: label, Success: true, Message: &msg, Return: value}, nil
			}
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return nil, fmt.Errorf("failed to stat file %q: %w", dst, err)
	}

	// Read before the rename replaces dst.
	diff, err := copyDiff(dst, staged)
	if err != nil {
		return nil, fail("%v", err)
	}
	if inst.WhatIf {
		r := changed(label, fmt.Sprintf("would copy %q to %q", src, dst), modeNote, diff)
		r.Return = value
		return r, nil
	}

	if err := os.Chmod(staged, mode); err != nil {
		return nil, fail("%v", err)
	}
	if err := os.Rename(staged, dst); err != nil {
		return nil, fail("%v", err)
	}
	r := changed(label, fmt.Sprintf("copied %q to %q", src, dst), modeNote, diff)
	r.Return = value
	return r, nil
}

// copyDiff is the diff from dst, which reads as empty if it doesn't exist, to
// staged. Files too large to compare aren't read at all.
func copyDiff(dst, staged string) (string, error) {
	var content [2][]byte
	for i, path := range []string{dst, staged} {
		info, err := os.Stat(path)
		if errors.Is(err, os.ErrNotExist) {
			continue
		} else if err != nil {
			return "", err
		}
		if info.Size() > diffutils.MaxUnified {
			return "", nil
		}
		if content[i], err = os.ReadFile(path); err != nil {
			return "", err
		}
	}
	return diffutils.Unified(content[0], content[1]), nil
}
