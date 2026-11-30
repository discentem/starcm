package installbin

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"testing"

	"github.com/discentem/starcm/functions/base"
	"github.com/discentem/starcm/functions/download"
	localstore "github.com/discentem/starcm/libraries/local_store"
	"github.com/discentem/starcm/libraries/macsig"
	shelllib "github.com/discentem/starcm/libraries/shell"
	"github.com/spf13/afero"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.starlark.net/starlark"
)

const (
	acme  = "Developer ID Application: Acme Inc. (ABCDE12345)"
	evil  = "Developer ID Application: Evil Corp (ZZZZZ99999)"
	other = "Developer ID Application: Other Co. (QQQQQ11111)"
)

var teamRe = regexp.MustCompile(`\(([A-Z0-9]{10})\)$`)

func sumOf(b []byte) string { s := sha256.Sum256(b); return hex.EncodeToString(s[:]) }

// signedTool is a "binary" whose first line says who signed it.
func signedTool(tag string) []byte { return []byte(tag + "\n#!/bin/sh\necho tool\n") }

func tgz(t *testing.T, files map[string][]byte) []byte {
	t.Helper()
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	for name, b := range files {
		require.NoError(t, tw.WriteHeader(&tar.Header{Name: name, Mode: 0o755, Size: int64(len(b)), Typeflag: tar.TypeReg}))
		_, err := tw.Write(b)
		require.NoError(t, err)
	}
	require.NoError(t, tw.Close())
	require.NoError(t, gz.Close())
	return buf.Bytes()
}

func zipOf(t *testing.T, files map[string][]byte) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for name, b := range files {
		w, err := zw.CreateHeader(&zip.FileHeader{Name: name, Method: zip.Deflate})
		require.NoError(t, err)
		_, err = w.Write(b)
		require.NoError(t, err)
	}
	require.NoError(t, zw.Close())
	return buf.Bytes()
}

// fakeCodesign answers codesign for a file whose first line is its signer.
type fakeCodesign struct {
	pending []string
	calls   int
	// failFor makes every check of a path containing this fail verification,
	// as a bad disk write of the copy would.
	failFor string
}

var _ shelllib.Executor = (*fakeCodesign)(nil)

func (f *fakeCodesign) Command(name string, args ...string) {
	f.pending = append([]string{name}, args...)
}
func (f *fakeCodesign) Stream(...io.WriteCloser) error { return errors.New("not used") }
func (f *fakeCodesign) ExitCode() (int, error)         { return 0, errors.New("not used") }

func (f *fakeCodesign) CombinedOutput() ([]byte, error) {
	f.calls++
	args := f.pending[1:]
	path := args[len(args)-1]
	if f.failFor != "" && strings.Contains(path, f.failFor) && args[0] == "--verify" {
		return []byte("a sealed resource is missing or invalid"), errors.New("exit status 1")
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return []byte("codesign: " + path + ": No such file or directory"), errors.New("exit status 1")
	}
	tag := strings.SplitN(string(b), "\n", 2)[0]
	switch {
	case args[0] == "--verify":
		for _, a := range args {
			if req, ok := strings.CutPrefix(a, "-R="); ok {
				if req == "notarized" {
					return nil, nil
				}
				if m := teamRe.FindStringSubmatch(tag); m != nil {
					if want, _ := macsig.Requirement(macsig.StatusDeveloperID, tag, m[1]); req == want {
						return nil, nil
					}
				}
				return []byte("failed to satisfy specified code requirement(s)\n"), errors.New("exit status 3")
			}
		}
		if tag == "broken" {
			return []byte("a sealed resource is missing or invalid"), errors.New("exit status 1")
		}
		return nil, nil
	case args[0] == "-dvvv":
		team := ""
		if m := teamRe.FindStringSubmatch(tag); m != nil {
			team = m[1]
		}
		return []byte("Authority=" + tag + "\nAuthority=Developer ID Certification Authority\nAuthority=Apple Root CA\nTeamIdentifier=" + team + "\n"), nil
	case args[0] == "-d":
		prefix := strings.TrimPrefix(args[1], "--extract-certificates=")
		for i, c := range []string{"leaf", "intermediate", "root"} {
			if err := os.WriteFile(prefix+strconv.Itoa(i), []byte(c), 0o600); err != nil {
				return nil, err
			}
		}
		return nil, nil
	}
	return nil, errors.New("unexpected codesign arguments")
}

type roundTrip func(*http.Request) (*http.Response, error)

func (r roundTrip) RoundTrip(req *http.Request) (*http.Response, error) { return r(req) }

type rig struct {
	t    *testing.T
	body []byte
	hits int
	mac  *fakeCodesign
	dir  string
	f    *download.Fetcher
	goos string
}

func newRig(t *testing.T, body []byte) *rig {
	t.Helper()
	r := &rig{t: t, body: body, mac: &fakeCodesign{}, dir: t.TempDir(), goos: "darwin"}
	client := &http.Client{Transport: roundTrip(func(req *http.Request) (*http.Response, error) {
		r.hits++
		return &http.Response{StatusCode: 200, ContentLength: int64(len(r.body)),
			Body: io.NopCloser(bytes.NewReader(r.body)), Request: req}, nil
	})}
	perms, err := localstore.NewPermissions()
	require.NoError(t, err)
	r.f = download.NewFetcher(afero.NewMemMapFs(), io.Discard,
		download.WithHTTPClient(client),
		download.WithStore(localstore.Lazy(filepath.Join(t.TempDir(), "store"), perms)))
	return r
}

func (r *rig) path(name string) string { return filepath.Join(r.dir, name) }

func (r *rig) run(source string, kw map[string]any) (*base.Result, error) {
	var kwargs []starlark.Tuple
	set := func(k string, v starlark.Value) { kwargs = append(kwargs, starlark.Tuple{starlark.String(k), v}) }
	set("label", starlark.String("tool"))
	if _, ok := kw["install_as"]; !ok {
		set("install_as", starlark.String(r.path("bin/tool")))
	}
	for k, v := range kw {
		switch x := v.(type) {
		case string:
			set(k, starlark.String(x))
		case bool:
			set(k, starlark.Bool(x))
		case int:
			set(k, starlark.MakeInt(x))
		}
	}
	a := &binAction{executor: r.mac, fetcher: r.f, goos: r.goos}
	return base.NewModule(context.Background(), "install_binary", binArgs, a).Call(nil, starlark.Tuple{starlark.String(source)}, kwargs)
}

func (r *rig) installed() string {
	b, err := os.ReadFile(r.path("bin/tool"))
	require.NoError(r.t, err)
	return string(b)
}

const url = "https://releases.example.com/tool-1.0.tar.gz"

func msg(r *base.Result) string { return *r.Message }

func TestPinnedArchiveWithoutSigner(t *testing.T) {
	tool := []byte("#!/bin/sh\necho tool\n")
	body := tgz(t, map[string][]byte{"tool-1.0/tool": tool, "tool-1.0/README": []byte("readme")})
	r := newRig(t, body)
	kw := map[string]any{"extract": "tool-1.0/tool", "sha256": sumOf(body)}

	res, err := r.run(url, kw)
	require.NoError(t, err)
	assert.True(t, res.Changed)
	assert.Equal(t, string(tool), r.installed())
	if runtime.GOOS != "windows" {
		info, _ := os.Stat(r.path("bin/tool"))
		assert.Equal(t, os.FileMode(0o755), info.Mode().Perm())
	}
	assert.NoFileExists(t, r.path("bin/README"), "only the member is installed")
	entries, _ := os.ReadDir(r.path("bin"))
	assert.Len(t, entries, 1, "no scratch file left next to the binary")
	assert.Zero(t, r.mac.calls, "no signer, so codesign is never run")

	// Same bytes already there: unchanged, and the store means no second download.
	res, err = r.run(url, kw)
	require.NoError(t, err)
	assert.False(t, res.Changed)
	assert.Contains(t, msg(res), "already installed")
	assert.Equal(t, 1, r.hits)

	// Modified: replaced.
	require.NoError(t, os.WriteFile(r.path("bin/tool"), []byte("tampered"), 0o755))
	res, err = r.run(url, kw)
	require.NoError(t, err)
	assert.True(t, res.Changed)
	assert.Contains(t, msg(res), "contents differ")
	assert.Equal(t, string(tool), r.installed())
}

func TestZipAndBareBinaryAndMode(t *testing.T) {
	tool := []byte("zipped tool")
	body := zipOf(t, map[string][]byte{"tool": tool})
	r := newRig(t, body)
	_, err := r.run("https://x.example.com/tool-1.0.zip", map[string]any{"extract": "tool", "sha256": sumOf(body)})
	require.NoError(t, err)
	assert.Equal(t, "zipped tool", r.installed())

	// A bare binary has no member, and mode is settable.
	bare := []byte("bare tool")
	r = newRig(t, bare)
	_, err = r.run("https://x.example.com/dl/tool", map[string]any{"sha256": sumOf(bare), "mode": 0o700})
	require.NoError(t, err)
	assert.Equal(t, "bare tool", r.installed())
	if runtime.GOOS != "windows" {
		info, _ := os.Stat(r.path("bin/tool"))
		assert.Equal(t, os.FileMode(0o700), info.Mode().Perm())
	}
}

func TestFileSource(t *testing.T) {
	body := tgz(t, map[string][]byte{"tool": []byte("local tool")})
	local := filepath.Join(t.TempDir(), "tool-1.0.tgz")
	require.NoError(t, os.WriteFile(local, body, 0o644))
	fileURL := "file://" + filepath.ToSlash(local)
	if !strings.HasPrefix(fileURL, "file:///") {
		fileURL = "file:///" + strings.TrimPrefix(fileURL, "file://")
	}
	r := newRig(t, nil)
	_, err := r.run(fileURL, map[string]any{"extract": "tool", "sha256": sumOf(body)})
	require.NoError(t, err)
	assert.Equal(t, "local tool", r.installed())
	assert.Zero(t, r.hits)

	r = newRig(t, nil)
	_, err = r.run(fileURL, map[string]any{"extract": "tool", "sha256": strings.Repeat("0", 64)})
	require.ErrorContains(t, err, "not the expected")
	assert.NoFileExists(t, r.path("bin/tool"))
}

func TestRefusals(t *testing.T) {
	body := tgz(t, map[string][]byte{"tool": []byte("x")})
	pin := sumOf(body)
	cases := map[string]struct {
		source string
		kw     map[string]any
		goos   string
		want   string
	}{
		"no pin and no signer":     {url, map[string]any{"extract": "tool"}, "darwin", "pass sha256 or signature"},
		"sha256 and signature":     {url, map[string]any{"extract": "tool", "sha256": pin, "signature": "s"}, "darwin", "not both"},
		"wrong sha256":             {url, map[string]any{"extract": "tool", "sha256": strings.Repeat("0", 64)}, "darwin", "sha256"},
		"archive without extract":  {url, map[string]any{"sha256": pin}, "darwin", "say which file to extract"},
		"extract for a bare file":  {"https://x.example.com/tool", map[string]any{"extract": "tool", "sha256": pin}, "darwin", "extract is for archives"},
		"nothing matches extract":  {url, map[string]any{"extract": "nope", "sha256": pin}, "darwin", `no file in`},
		"http without the flag":    {"http://x.example.com/tool-1.0.tar.gz", map[string]any{"extract": "tool", "sha256": pin}, "darwin", "--allow-insecure-http"},
		"signer off macOS":         {url, map[string]any{"extract": "tool", "sha256": pin, "signer": acme}, "linux", "signer only works on macOS"},
		"signer without Team ID":   {url, map[string]any{"extract": "tool", "signer": "Acme"}, "darwin", "Team ID"},
		"notarized without signer": {url, map[string]any{"extract": "tool", "sha256": pin, "require_notarized": true}, "darwin", "needs a signer"},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			r := newRig(t, body)
			r.goos = c.goos
			_, err := r.run(c.source, c.kw)
			require.ErrorContains(t, err, c.want)
			assert.NoFileExists(t, r.path("bin/tool"))
		})
	}
}

func TestSignerChecksTheInstalledCopy(t *testing.T) {
	body := tgz(t, map[string][]byte{"tool": signedTool(acme)})
	r := newRig(t, body)
	kw := map[string]any{"extract": "tool", "sha256": sumOf(body), "signer": acme}

	res, err := r.run(url, kw)
	require.NoError(t, err)
	assert.True(t, res.Changed)
	assert.Contains(t, msg(res), "signed by")
	assert.Equal(t, 1, r.hits)

	// Installed and signed by the signer: nothing is fetched or unpacked.
	res, err = r.run(url, kw)
	require.NoError(t, err)
	assert.False(t, res.Changed)
	assert.Equal(t, 1, r.hits, "no fetch")

	// Modified (codesign --verify fails) or signed by someone else: replaced.
	for _, bad := range []string{"broken", evil} {
		require.NoError(t, os.WriteFile(r.path("bin/tool"), signedTool(bad), 0o755))
		res, err = r.run(url, kw)
		require.NoError(t, err, bad)
		assert.True(t, res.Changed, bad)
		assert.Equal(t, string(signedTool(acme)), r.installed())
	}

	// The wrong signer is refused and the existing binary survives.
	r2 := newRig(t, body)
	require.NoError(t, os.MkdirAll(r2.path("bin"), 0o755))
	require.NoError(t, os.WriteFile(r2.path("bin/tool"), signedTool(other), 0o755))
	_, err = r2.run(url, map[string]any{"extract": "tool", "sha256": sumOf(body), "signer": evil})
	require.ErrorContains(t, err, "not the expected")
	assert.Equal(t, string(signedTool(other)), r2.installed())
	entries, _ := os.ReadDir(r2.path("bin"))
	assert.Len(t, entries, 1)
}

func TestWhatIfChangesNothing(t *testing.T) {
	body := tgz(t, map[string][]byte{"tool": signedTool(acme)})
	r := newRig(t, body)
	a := &binAction{executor: r.mac, fetcher: r.f, goos: "darwin"}
	res, err := base.NewModule(context.Background(), "install_binary", binArgs, a).Call(nil, starlark.Tuple{starlark.String(url)}, []starlark.Tuple{
		{starlark.String("install_as"), starlark.String(r.path("bin/tool"))}, {starlark.String("extract"), starlark.String("tool")},
		{starlark.String("sha256"), starlark.String(sumOf(body))}, {starlark.String("signer"), starlark.String(acme)},
		{starlark.String("label"), starlark.String("tool")}, {starlark.String("what_if"), starlark.True},
	})
	require.NoError(t, err)
	assert.True(t, res.Changed)
	assert.Contains(t, msg(res), "would install")
	assert.Zero(t, r.hits)
	assert.NoFileExists(t, r.path("bin/tool"))
}

func TestCorruptCopyIsNeverInstalled(t *testing.T) {
	body := tgz(t, map[string][]byte{"tool": signedTool(acme)})
	r := newRig(t, body)
	require.NoError(t, os.MkdirAll(r.path("bin"), 0o755))
	require.NoError(t, os.WriteFile(r.path("bin/tool"), signedTool("broken"), 0o755))
	r.mac.failFor = ".starcm-new-"
	_, err := r.run(url, map[string]any{"extract": "tool", "sha256": sumOf(body), "signer": acme})
	require.ErrorContains(t, err, "does not match signer")
	assert.Equal(t, string(signedTool("broken")), r.installed(), "the old binary is still there")
	entries, _ := os.ReadDir(r.path("bin"))
	assert.Len(t, entries, 1, "the bad copy was cleaned up")
}

func TestExtractGlob(t *testing.T) {
	files := map[string][]byte{
		"tool-1.0/tool":        []byte("the tool"),
		"tool-1.0/README":      []byte("readme"),
		"tool-1.0/docs/README": []byte("docs"),
	}
	body := tgz(t, files)
	// The version folder is what changes each release; the glob doesn't.
	for _, pattern := range []string{"tool-1.0/tool", "*/tool", "**/tool", "tool-*/tool"} {
		r := newRig(t, body)
		_, err := r.run(url, map[string]any{"extract": pattern, "sha256": sumOf(body)})
		require.NoError(t, err, pattern)
		assert.Equal(t, "the tool", r.installed(), pattern)
	}

	// Several matches is an error that lists them; nothing is guessed.
	r := newRig(t, body)
	_, err := r.run(url, map[string]any{"extract": "**/README", "sha256": sumOf(body)})
	require.ErrorContains(t, err, `"**/README" matches 2 files`)
	require.ErrorContains(t, err, "tool-1.0/README")
	require.ErrorContains(t, err, "tool-1.0/docs/README")
	assert.NoFileExists(t, r.path("bin/tool"))

	// None is an error too.
	_, err = r.run(url, map[string]any{"extract": "**/nope", "sha256": sumOf(body)})
	require.ErrorContains(t, err, `no file in`)
	require.ErrorContains(t, err, `matches "**/nope"`)
}
