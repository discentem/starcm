// Package globmatch matches slash-separated names, such as the entries of an
// archive, against a glob. Unlike a filesystem glob it never touches disk.
//
// Within one path segment the syntax is path.Match's (*, ?, [a-z], \ escape).
// A segment that is exactly ** matches any number of whole segments,
// including none, so "**/jj" matches "jj" and "dist/linux/jj".
package globmatch

import (
	"path"
	"strings"
)

// Match reports whether name matches pattern. An error means the pattern is
// malformed.
func Match(pattern, name string) (bool, error) {
	if err := Validate(pattern); err != nil {
		return false, err
	}
	return match(strings.Split(pattern, "/"), strings.Split(name, "/")), nil
}

// Validate returns an error if pattern is malformed.
func Validate(pattern string) error {
	for _, seg := range strings.Split(pattern, "/") {
		if seg == "**" {
			continue
		}
		if _, err := path.Match(seg, ""); err != nil {
			return err
		}
	}
	return nil
}

func match(pat, name []string) bool {
	for len(pat) > 0 {
		if pat[0] == "**" {
			// Collapse repeats, then try every split point.
			for len(pat) > 0 && pat[0] == "**" {
				pat = pat[1:]
			}
			if len(pat) == 0 {
				return true
			}
			for i := 0; i <= len(name); i++ {
				if match(pat, name[i:]) {
					return true
				}
			}
			return false
		}
		if len(name) == 0 {
			return false
		}
		ok, err := path.Match(pat[0], name[0])
		if err != nil || !ok {
			return false
		}
		pat, name = pat[1:], name[1:]
	}
	return len(name) == 0
}
