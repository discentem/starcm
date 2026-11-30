package download

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	localstore "github.com/discentem/starcm/libraries/local_store"
	"github.com/spf13/afero"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestParseSource(t *testing.T) {
	f := &Fetcher{}
	file := filepath.Join(t.TempDir(), "Thing.dmg")
	require.NoError(t, os.WriteFile(file, []byte("x"), 0o644))
	fileURL := "file://" + filepath.ToSlash(file)
	if !strings.HasPrefix(fileURL, "file:///") {
		fileURL = "file:///" + strings.TrimPrefix(fileURL, "file://")
	}

	s, err := f.ParseSource(fileURL)
	require.NoError(t, err)
	assert.Equal(t, file, s.Local)
	assert.Equal(t, "Thing.dmg", s.Name())

	s, err = f.ParseSource("https://example.com/dl/Thing.zip?x=1")
	require.NoError(t, err)
	assert.Empty(t, s.Local)
	assert.Equal(t, "Thing.zip", s.Name())
	_, err = f.ParseSource("s3://bucket/key.tgz")
	require.NoError(t, err)

	for _, bad := range []string{"", "http://example.com/a", "ftp://example.com/a", "file://relative/x", "file://host/x", "file:///" + "no/such/file.dmg"} {
		_, err = f.ParseSource(bad)
		assert.Error(t, err, bad)
	}
	assert.ErrorContains(t, func() error { _, err := f.ParseSource("http://example.com/a"); return err }(), "--allow-insecure-http")

	f = &Fetcher{allowHTTP: true}
	_, err = f.ParseSource("http://example.com/a")
	assert.NoError(t, err)
}

func TestObtain(t *testing.T) {
	perms, err := localstore.NewPermissions()
	require.NoError(t, err)
	newFetcher := func() *Fetcher {
		return &Fetcher{
			httpClient: serving("hello world"),
			fsys:       afero.NewMemMapFs(),
			store:      localstore.Lazy(filepath.Join(t.TempDir(), "store"), perms),
		}
	}
	const hash = "b94d27b9934d3e08a52e52d7da7dabfac484efe37a5380ee9088f7ace2efcde9"
	ctx := context.Background()
	dir := t.TempDir()

	// Remote, pinned: through the store, then a private copy.
	f := newFetcher()
	sum, err := f.Obtain(ctx, Source{Raw: "https://example.com/a.txt"}, Request{Label: "x", SHA256: hash}, nil, filepath.Join(dir, "pinned"))
	require.NoError(t, err)
	assert.Equal(t, hash, sum)
	b, _ := os.ReadFile(filepath.Join(dir, "pinned"))
	assert.Equal(t, "hello world", string(b))

	// Remote, unpinned: still stored, and the hash is reported.
	sum, err = f.Obtain(ctx, Source{Raw: "https://example.com/a.txt"}, Request{Label: "x"}, nil, filepath.Join(dir, "floating"))
	require.NoError(t, err)
	assert.Equal(t, hash, sum)

	// A wrong pin is refused.
	_, err = newFetcher().Obtain(ctx, Source{Raw: "https://example.com/a.txt"}, Request{Label: "x", SHA256: strings.Repeat("0", 64)}, nil, filepath.Join(dir, "wrong"))
	assert.Error(t, err)

	// Local: copied, and a pin is checked.
	local := filepath.Join(dir, "local.txt")
	require.NoError(t, os.WriteFile(local, []byte("hello world"), 0o644))
	sum, err = f.Obtain(ctx, Source{Raw: "file://" + local, Local: local}, Request{Label: "x", SHA256: hash}, nil, filepath.Join(dir, "copy"))
	require.NoError(t, err)
	assert.Equal(t, hash, sum)
	_, err = f.Obtain(ctx, Source{Raw: "file://" + local, Local: local}, Request{Label: "x", SHA256: strings.Repeat("1", 64)}, nil, filepath.Join(dir, "copy2"))
	assert.ErrorContains(t, err, "not the expected")
}
