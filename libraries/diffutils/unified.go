package diffutils

import (
	"bytes"
	"strings"
	"unicode/utf8"

	"github.com/pmezard/go-difflib/difflib"
)

// MaxUnified is the largest content Unified compares.
const MaxUnified = 1 << 20

// Unified returns a unified diff that turns before into after, or "" when
// they're the same, or either is binary or over 1 MiB. Unlike GitDiff, its
// format is stable, so it can be shown to people and checked in tests.
func Unified(before, after []byte) string {
	for _, b := range [][]byte{before, after} {
		if len(b) > MaxUnified || bytes.IndexByte(b, 0) >= 0 || !utf8.Valid(b) {
			return ""
		}
	}
	// GetUnifiedDiffString only fails if writing to its buffer does.
	out, _ := difflib.GetUnifiedDiffString(difflib.UnifiedDiff{
		A:       splitLines(string(before)),
		B:       splitLines(string(after)),
		Context: 3,
	})
	return out
}

// splitLines keeps each line's newline, adding one to a last line without it
// so the diff's lines don't run together.
func splitLines(s string) []string {
	if s == "" {
		return nil
	}
	if !strings.HasSuffix(s, "\n") {
		s += "\n"
	}
	return strings.SplitAfter(s, "\n")[:strings.Count(s, "\n")]
}
