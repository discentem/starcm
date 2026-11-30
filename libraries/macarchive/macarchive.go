// Package macarchive unpacks macOS .app bundles from .zip archives and .dmg
// disk images with the system's own tools, which keep what a code signature
// depends on (symlinks, extended attributes, resource forks) and which a
// pure-Go unzip does not.
//
// It is deliberately separate from functions/extract, which unpacks plain
// files portably and refuses symbolic links so a hostile archive can't write
// outside its destination. A bundle needs its symlinks, so it is a different
// job, not a second copy of that one.
package macarchive

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	shelllib "github.com/discentem/starcm/libraries/shell"
)

// Format is the kind of archive a file is.
type Format string

const (
	Zip     Format = "zip"
	DiskImg Format = "dmg"
)

const (
	dittoBin   = "/usr/bin/ditto"
	hdiutilBin = "/usr/bin/hdiutil"
	shBin      = "/bin/sh"
)

// Sniff reports a file's format from its bytes, not its name: vendor
// download URLs often have no extension. Anything that isn't a zip is
// treated as a disk image, which hdiutil then accepts or rejects.
func Sniff(path string) (Format, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	magic := make([]byte, 4)
	n, _ := io.ReadFull(f, magic)
	if n == 4 && string(magic) == "PK\x03\x04" {
		return Zip, nil
	}
	return DiskImg, nil
}

// Unpacker runs ditto and hdiutil with an executor.
type Unpacker struct {
	Executor shelllib.Executor
}

// Ditto copies src to dst preserving everything a signature covers.
func (u Unpacker) Ditto(src, dst string) error {
	if out, err := shelllib.CombinedOutput(u.Executor, dittoBin, src, dst); err != nil {
		return fmt.Errorf("ditto %s: %w\n%s", src, err, strings.TrimSpace(string(out)))
	}
	return nil
}

// ExtractApp finds <app>.app in the archive, copies it to stage/<app>.app
// and returns that path. work is a scratch directory for the unzip or mount
// point; the caller removes it.
func (u Unpacker) ExtractApp(archive, app, work, stage string) (string, error) {
	format, err := Sniff(archive)
	if err != nil {
		return "", err
	}
	target := filepath.Join(stage, app+".app")
	switch format {
	case Zip:
		dir := filepath.Join(work, "unzipped")
		if out, err := shelllib.CombinedOutput(u.Executor, dittoBin, "-xk", archive, dir); err != nil {
			return "", fmt.Errorf("unzip: %w\n%s", err, strings.TrimSpace(string(out)))
		}
		for _, pattern := range []string{
			filepath.Join(dir, app+".app"),
			filepath.Join(dir, "*", app+".app"),
		} {
			if m, _ := filepath.Glob(pattern); len(m) > 0 {
				return target, u.Ditto(m[0], target)
			}
		}
		return "", fmt.Errorf("%s.app not found in the archive", app)
	default:
		mnt := filepath.Join(work, "mnt")
		if err := os.Mkdir(mnt, 0o700); err != nil {
			return "", err
		}
		// Some images show a license and wait for "Y" on stdin.
		if out, err := shelllib.CombinedOutput(u.Executor, shBin, "-c",
			`printf 'Y\n' | "$1" attach -nobrowse -readonly -noautoopen -mountpoint "$2" "$3" -quiet`,
			"sh", hdiutilBin, mnt, archive); err != nil {
			return "", fmt.Errorf("hdiutil attach: %w\n%s", err, strings.TrimSpace(string(out)))
		}
		defer shelllib.CombinedOutput(u.Executor, hdiutilBin, "detach", mnt, "-force", "-quiet")
		src := filepath.Join(mnt, app+".app")
		if _, err := os.Stat(src); err != nil {
			return "", fmt.Errorf("%s.app not found in the disk image", app)
		}
		return target, u.Ditto(src, target)
	}
}
