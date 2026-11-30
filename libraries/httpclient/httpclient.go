// Package httpclient is starcm's one place for outgoing HTTP: the shared
// client and the helpers built on it. Everything that fetches over HTTP
// (download, install_mac_*, load_remote, ...) goes through here, so transport
// policy such as proxies, extra CAs, TLS versions and timeouts is set once.
package httpclient

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"sync"
	"time"
)

// Options is the transport policy. The zero value is right for most
// machines: proxies come from the environment (HTTPS_PROXY, HTTP_PROXY,
// NO_PROXY) and TLS 1.2 is the minimum.
type Options struct {
	// ProxyURL, when set, replaces the environment's proxy settings.
	ProxyURL string
}

var (
	mu     sync.Mutex
	opts   Options
	shared *http.Client
)

// Configure sets the policy for the shared client. Call it before the first
// Shared(), such as from a command line flag; later calls are an error.
func Configure(o Options) error {
	mu.Lock()
	defer mu.Unlock()
	if shared != nil {
		return errors.New("httpclient: Configure after the shared client was created")
	}
	if o.ProxyURL != "" {
		if _, err := url.Parse(o.ProxyURL); err != nil {
			return fmt.Errorf("httpclient: bad proxy URL: %w", err)
		}
	}
	opts = o
	return nil
}

// Shared returns starcm's process-wide client. It sets no overall timeout,
// since downloads can be large; callers bound a request with its context.
func Shared() *http.Client {
	mu.Lock()
	defer mu.Unlock()
	if shared == nil {
		shared = New(opts)
	}
	return shared
}

// New builds a client with policy o. Use Shared() unless a test needs its
// own.
func New(o Options) *http.Client {
	proxy := http.ProxyFromEnvironment
	if o.ProxyURL != "" {
		if u, err := url.Parse(o.ProxyURL); err == nil {
			proxy = http.ProxyURL(u)
		}
	}
	return &http.Client{
		Transport: &http.Transport{
			Proxy:                 proxy,
			DialContext:           (&net.Dialer{Timeout: 30 * time.Second, KeepAlive: 30 * time.Second}).DialContext,
			TLSClientConfig:       &tls.Config{MinVersion: tls.VersionTLS12},
			TLSHandshakeTimeout:   30 * time.Second,
			ResponseHeaderTimeout: 2 * time.Minute,
			ForceAttemptHTTP2:     true,
		},
		CheckRedirect: checkRedirect,
	}
}

// checkRedirect follows up to 10 redirects and refuses to leave https for
// http, which would hand a verified fetch to anyone on the path.
func checkRedirect(req *http.Request, via []*http.Request) error {
	if len(via) >= 10 {
		return errors.New("stopped after 10 redirects")
	}
	if prev := via[len(via)-1]; prev.URL.Scheme == "https" && req.URL.Scheme != "https" {
		return fmt.Errorf("refusing redirect from https to %s", req.URL.Redacted())
	}
	return nil
}

// Open GETs rawURL and returns the body and its length (-1 if unknown). Any
// status but 200 is an error. client may be nil for Shared(). The caller
// closes the body.
func Open(ctx context.Context, client *http.Client, rawURL string) (io.ReadCloser, int64, error) {
	if client == nil {
		client = Shared()
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, 0, err
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, 0, err
	}
	if resp.StatusCode != http.StatusOK {
		resp.Body.Close()
		return nil, 0, fmt.Errorf("failed to download file %q: %s", rawURL, resp.Status)
	}
	return resp.Body, resp.ContentLength, nil
}

// Download saves rawURL's body to dst, which must not exist.
func Download(ctx context.Context, client *http.Client, rawURL, dst string) error {
	body, _, err := Open(ctx, client, rawURL)
	if err != nil {
		return err
	}
	defer body.Close()
	f, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	if _, err := io.Copy(f, body); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}
