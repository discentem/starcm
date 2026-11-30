package httpclient

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestDownloadAndRedirects(t *testing.T) {
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/missing":
			http.NotFound(w, r)
		case "/to-http":
			http.Redirect(w, r, "http://example.com/x", http.StatusFound)
		default:
			w.Write([]byte("body"))
		}
	}))
	defer srv.Close()
	d := t.TempDir()
	c := New(Options{})
	c.Transport = srv.Client().Transport // trust the test certificate
	ctx := context.Background()

	require.NoError(t, Download(ctx, c, srv.URL+"/ok", filepath.Join(d, "a")))
	b, _ := os.ReadFile(filepath.Join(d, "a"))
	assert.Equal(t, "body", string(b))
	assert.ErrorContains(t, Download(ctx, c, srv.URL+"/missing", filepath.Join(d, "b")), "404")
	assert.Error(t, Download(ctx, c, srv.URL+"/ok", filepath.Join(d, "a")), "must not overwrite")
	assert.ErrorContains(t, Download(ctx, c, srv.URL+"/to-http", filepath.Join(d, "c")), "refusing redirect")
}

func TestProxyOption(t *testing.T) {
	c := New(Options{ProxyURL: "http://proxy.internal:3128"})
	req, _ := http.NewRequest("GET", "https://example.com/", nil)
	got, err := c.Transport.(*http.Transport).Proxy(req)
	require.NoError(t, err)
	assert.Equal(t, &url.URL{Scheme: "http", Host: "proxy.internal:3128"}, got)
	assert.Equal(t, uint16(0x0303), c.Transport.(*http.Transport).TLSClientConfig.MinVersion)
}

func TestConfigureAfterSharedFails(t *testing.T) {
	shared = nil
	require.NoError(t, Configure(Options{}))
	Shared()
	assert.Error(t, Configure(Options{}))
	shared = nil
}
