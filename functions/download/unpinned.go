package download

import (
	"context"
	"fmt"
	"io"
	neturl "net/url"
	"os"
	"path"
	"path/filepath"

	starcmsha256 "github.com/discentem/starcm/libraries/sha256"
)

// FetchUnpinned downloads url into the local store without a sha256 or
// signature to check it against. It is not reachable from Starlark's
// download(), which always pins: it exists for callers that verify the
// content themselves, such as install_mac_dmg()/install_mac_zip() checking a code signature.
//
// Only https URLs are accepted, or http ones under --allow-insecure-http. The file is stored under its own sha256, so
// the store and its re-hash check (--store-dir, StoreCheck) work as for a
// pinned download, but unlike one it is fetched again on every call: nothing
// says which bytes to expect, so nothing can be reused. Fetched.SHA256 is the
// hash of what arrived.
func (f *Fetcher) FetchUnpinned(ctx context.Context, rawURL string, req Request) (Fetched, error) {
	if req.SHA256 != "" || req.Signature != "" {
		return Fetched{}, req.errorf("FetchUnpinned is for downloads with no pin; use FetchURL")
	}
	u, err := neturl.Parse(rawURL)
	if err != nil || (u.Scheme != "https" && !(u.Scheme == "http" && f.allowHTTP)) {
		return Fetched{}, req.errorf("an unpinned download must be https, not %q (http needs --allow-insecure-http)", rawURL)
	}
	if f.store == nil {
		return Fetched{}, req.errorf("no store is configured")
	}
	name := req.FileName
	if name == "" {
		name = path.Base(u.Path)
	}
	if name == "" || name == "." || name == "/" {
		return Fetched{}, req.errorf("can't name the stored file; pass FileName")
	}

	body, size, err := f.httpGet(ctx, rawURL)
	if err != nil {
		return Fetched{}, err
	}
	body = f.withProgress(body, size, rawURL, req.LiveProgress)
	defer body.Close()

	// Spool to a private file to learn the hash, then hand it to the store,
	// which files it under that hash and re-checks it.
	dir, err := os.MkdirTemp("", "starcm-unpinned-")
	if err != nil {
		return Fetched{}, err
	}
	defer os.RemoveAll(dir)
	spool, err := os.OpenFile(filepath.Join(dir, "body"), os.O_RDWR|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return Fetched{}, err
	}
	defer spool.Close()
	hasher := starcmsha256.New()
	if _, err := io.Copy(io.MultiWriter(spool, hasher), body); err != nil {
		return Fetched{}, err
	}
	f.endProgress(req.LiveProgress)
	sum := starcmsha256.Hex(hasher)
	if _, err := spool.Seek(0, io.SeekStart); err != nil {
		return Fetched{}, err
	}
	store, err := f.store()
	if err != nil {
		return Fetched{}, err
	}
	stored, err := store.Put(sum, name, spool)
	if err != nil {
		return Fetched{}, err
	}
	return Fetched{
		Path:    stored,
		Changed: true,
		SHA256:  sum,
		Message: fmt.Sprintf("downloaded %s to %s (unpinned, sha256 %s)", rawURL, stored, sum),
	}, nil
}
