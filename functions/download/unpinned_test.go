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

func TestFetchUnpinned(t *testing.T) {
	perms, err := localstore.NewPermissions()
	require.NoError(t, err)
	f := &Fetcher{
		httpClient: serving("hello world"),
		fsys:       afero.NewMemMapFs(),
		store:      localstore.Lazy(filepath.Join(t.TempDir(), "store"), perms),
	}
	const hash = "b94d27b9934d3e08a52e52d7da7dabfac484efe37a5380ee9088f7ace2efcde9"
	ctx := context.Background()

	got, err := f.FetchUnpinned(ctx, "https://example.com/dl/Hello.dmg?x=1", Request{Label: "x"})
	require.NoError(t, err)
	assert.Equal(t, hash, got.SHA256)
	assert.True(t, got.Changed)
	assert.True(t, strings.HasSuffix(got.Path, filepath.Join("sha256", hash, "Hello.dmg")), got.Path)
	b, err := os.ReadFile(got.Path)
	require.NoError(t, err)
	assert.Equal(t, "hello world", string(b))

	// A file name can be given, e.g. when the URL has none.
	got, err = f.FetchUnpinned(ctx, "https://example.com/api/download", Request{Label: "x", FileName: "App.zip"})
	require.NoError(t, err)
	assert.True(t, strings.HasSuffix(got.Path, "App.zip"))
}

func TestFetchUnpinnedRefusals(t *testing.T) {
	perms, err := localstore.NewPermissions()
	require.NoError(t, err)
	f := &Fetcher{
		httpClient: serving("x"),
		fsys:       afero.NewMemMapFs(),
		store:      localstore.Lazy(filepath.Join(t.TempDir(), "store"), perms),
	}
	ctx := context.Background()
	_, err = f.FetchUnpinned(ctx, "http://example.com/a.zip", Request{Label: "x"})
	assert.ErrorContains(t, err, "must be https")
	assert.ErrorContains(t, err, "--allow-insecure-http")
	_, err = f.FetchUnpinned(ctx, "https://example.com/a.zip", Request{Label: "x", SHA256: strings.Repeat("0", 64)})
	assert.ErrorContains(t, err, "no pin")
	_, err = (&Fetcher{httpClient: serving("x")}).FetchUnpinned(ctx, "https://example.com/a.zip", Request{Label: "x"})
	assert.ErrorContains(t, err, "no store")
}

func TestFetchUnpinnedAllowsHTTPOnlyWithTheFlag(t *testing.T) {
	perms, err := localstore.NewPermissions()
	require.NoError(t, err)
	f := &Fetcher{
		httpClient: serving("hello world"),
		fsys:       afero.NewMemMapFs(),
		store:      localstore.Lazy(filepath.Join(t.TempDir(), "store"), perms),
		allowHTTP:  true,
	}
	got, err := f.FetchUnpinned(context.Background(), "http://example.com/a.zip", Request{Label: "x"})
	require.NoError(t, err)
	assert.True(t, strings.HasSuffix(got.Path, "a.zip"))
	assert.False(t, (*Fetcher)(nil).AllowsInsecureHTTP())
}
