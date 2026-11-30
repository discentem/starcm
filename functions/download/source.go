package download

import (
	"context"
	"fmt"
	neturl "net/url"
	"os"
	"path/filepath"
	"runtime"

	"github.com/discentem/starcm/libraries/fileutils"
)

// Source is where something to install comes from: a file on this machine,
// or a remote address the Fetcher gets. It is what the first argument of
// install_mac_app(), install_mac_dmg(), install_mac_zip() and
// install_binary() means.
type Source struct {
	// Raw is the source as given.
	Raw string
	// Local is the absolute path for a file:// source, "" for a remote one.
	Local string
}

// ParseSource reads such an argument: an https:// or s3:// address, an
// http:// one when --allow-insecure-http is on, or file:///absolute/path
// (which must exist).
func (f *Fetcher) ParseSource(raw string) (Source, error) {
	u, err := neturl.Parse(raw)
	if err != nil || raw == "" {
		return Source{}, fmt.Errorf("source must be an https:// address or a file:// path, not %q", raw)
	}
	switch {
	case u.Scheme == "file":
		path := filePath(u)
		if u.Host != "" || !filepath.IsAbs(path) {
			return Source{}, fmt.Errorf("a file:// source needs an absolute path, like file:///Users/me/Thing.dmg, not %q", raw)
		}
		if _, err := os.Stat(path); err != nil {
			return Source{}, err
		}
		return Source{Raw: raw, Local: filepath.Clean(path)}, nil
	case u.Scheme == "https" || u.Scheme == "s3":
		return Source{Raw: raw}, nil
	case u.Scheme == "http" && f.AllowsInsecureHTTP():
		return Source{Raw: raw}, nil
	}
	return Source{}, fmt.Errorf("source must be an https:// address or a file:// path, not %q; http is refused unless starcm runs with --allow-insecure-http", raw)
}

// filePath is the local path a file:// URL names. On Windows file:///C:/x
// parses as /C:/x, so the leading slash goes.
func filePath(u *neturl.URL) string {
	p := u.Path
	if runtime.GOOS == "windows" && len(p) > 2 && p[0] == '/' && p[2] == ':' {
		p = p[1:]
	}
	return filepath.FromSlash(p)
}

// Name is a file name for what the source holds: the last part of its path.
func (s Source) Name() string {
	if s.Local != "" {
		return filepath.Base(s.Local)
	}
	if u, err := neturl.Parse(s.Raw); err == nil {
		return filepath.Base(filepath.FromSlash(u.Path))
	}
	return ""
}

// Obtain gets the source into a private file at dst (which must not exist)
// and returns the sha256 of what was written, so what a caller checks is
// what it uses.
//
// A remote source goes through the Fetcher, as download() does: pinned by
// req.SHA256 or req.Signature, or, with neither, stored under its own hash
// and left for the caller to verify some other way (a code signature). A
// file:// source is copied, and checked against req.SHA256 when that is set.
// check, when not nil, runs on a file from the local store first.
func (f *Fetcher) Obtain(ctx context.Context, src Source, req Request, check func(path string) error, dst string) (string, error) {
	from := src.Local
	if from == "" {
		var got Fetched
		var err error
		if req.SHA256 != "" || req.Signature != "" {
			remote, err := ParseRemote(src.Raw, req.Signature, "", "")
			if err != nil {
				return "", req.errorf("%v", err)
			}
			req.FileName = remote.Name
			got, err = f.FetchRemote(ctx, remote, req)
			if err != nil {
				return "", err
			}
		} else if got, err = f.FetchUnpinned(ctx, src.Raw, req); err != nil {
			return "", err
		}
		if check != nil {
			if err := check(got.Path); err != nil {
				return "", req.errorf("%w", err)
			}
		}
		from = got.Path
	}
	sum, err := fileutils.CopyNew(from, dst, 0o600)
	if err != nil {
		return "", req.errorf("%w", err)
	}
	if src.Local != "" && req.SHA256 != "" && sum != req.SHA256 {
		return "", req.errorf("%s has sha256 %s, not the expected %s", src.Raw, sum, req.SHA256)
	}
	return sum, nil
}
