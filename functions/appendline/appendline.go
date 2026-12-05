// Package appendline implements append(): make sure a file has a line.
package appendline

import (
	"context"
	"fmt"
	"strings"

	"github.com/discentem/starcm/functions/base"
	"github.com/discentem/starcm/libraries/diffutils"
	"github.com/spf13/afero"
)

type appendAction struct {
	fsys afero.Fs
}

var _ base.Action = (*appendAction)(nil)

// Execute adds line to the file at path unless the file already has it, as a
// whole line. It goes at the end, or above the first line equal to before.
func (a *appendAction) Execute(inst *base.FunctionInstance) (*base.Result, error) {
	label := inst.Label
	fail := func(format string, args ...any) error {
		return fmt.Errorf("append(label=%q): %s", label, fmt.Sprintf(format, args...))
	}
	path, _, err := inst.AbsPath("path")
	if err != nil {
		return nil, err
	}
	line, _ := base.Get[string](inst, "line")
	before, hasBefore := base.Get[string](inst, "before")
	for name, v := range map[string]string{"line": line, "before": before} {
		if strings.ContainsAny(v, "\r\n") {
			return nil, fail("%s must be a single line", name)
		}
	}

	info, err := a.fsys.Stat(path)
	if err != nil {
		return nil, fail("%v", err)
	}
	if info.IsDir() {
		return nil, fail("%q is a directory, not a file", path)
	}
	data, err := afero.ReadFile(a.fsys, path)
	if err != nil {
		return nil, fail("%v", err)
	}
	old := string(data)

	// SplitAfter keeps each line's ending, so the rest of the file is
	// written back byte for byte.
	lines := strings.SplitAfter(old, "\n")
	if lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	eol := "\n"
	if strings.Contains(old, "\r\n") {
		eol = "\r\n"
	}
	at := -1
	for i, l := range lines {
		text := strings.TrimRight(l, "\r\n")
		if text == line {
			msg := fmt.Sprintf("file %q already has the line", path)
			return &base.Result{Label: label, Success: true, Message: &msg}, nil
		}
		if hasBefore && at < 0 && text == before {
			at = i
		}
	}

	var updated string
	switch {
	case !hasBefore:
		updated = old
		if old != "" && !strings.HasSuffix(old, "\n") {
			updated += eol
		}
		updated += line + eol
	case at < 0:
		return nil, fail("%q has no line %q to add it before", path, before)
	default:
		updated = strings.Join(lines[:at], "") + line + eol + strings.Join(lines[at:], "")
	}

	diff := diffutils.GitDiff(old, updated)
	msg := fmt.Sprintf("added the line to %q", path)
	if inst.WhatIf {
		msg = fmt.Sprintf("would add the line to %q", path)
	} else if err := afero.WriteFile(a.fsys, path, []byte(updated), info.Mode().Perm()); err != nil {
		return nil, fail("%v", err)
	}
	return &base.Result{Label: label, Success: true, Changed: true, Message: &msg, Diff: &diff}, nil
}

// appendArgs are append()'s own arguments.
var appendArgs = []base.ArgPair{
	base.Arg[string]("path"),
	base.Arg[string]("line"),
	base.OptionalArgAllowNone[string]("before"),
}

// New returns the append() function.
func New(ctx context.Context, fsys afero.Fs) *base.Module {
	return base.NewModule(ctx, "append", appendArgs, &appendAction{fsys: fsys})
}
