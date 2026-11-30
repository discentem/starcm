package macapp

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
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

// These tests run the install functions' whole flow with no Mac, network or real app.
// An "archive" is a few bytes saying what app it holds and who signed it;
// fakeMac unpacks one into a directory with a tag file, and answers codesign
// the way macOS would for that tag. The real macsig, Fetcher and local store
// do everything else.

const (
	acme  = "Developer ID Application: Acme Inc. (ABCDE12345)"
	evil  = "Developer ID Application: Evil Corp (ZZZZZ99999)"
	other = "Developer ID Application: Other Co. (QQQQQ11111)"
)

var teamRe = regexp.MustCompile(`\(([A-Z0-9]{10})\)$`)

// zipOf and dmgOf make archives that Sniff tells apart: "PK\x03\x04" is a zip.
// notarized is "yes" or "no".
func zipOf(app, tag, notarized string) []byte {
	return []byte("PK\x03\x04" + app + "\n" + tag + "\n" + notarized)
}
func dmgOf(app, tag, notarized string) []byte {
	return []byte("DMG!" + app + "\n" + tag + "\n" + notarized)
}

func parse(archive []byte) (app, tag, notarized string) {
	parts := strings.SplitN(string(archive[4:]), "\n", 3)
	return parts[0], parts[1], parts[2]
}

func sumOf(b []byte) string { s := sha256.Sum256(b); return hex.EncodeToString(s[:]) }

type fakeMac struct {
	pending []string
	calls   [][]string
	// failDittoInto makes ditto fail when its destination contains this.
	failDittoInto string
	// corruptDittoInto makes a ditto into a path containing this succeed but
	// leave a copy that fails codesign, as a bad disk write would.
	corruptDittoInto string
}

var _ shelllib.Executor = (*fakeMac)(nil)

func (f *fakeMac) Command(name string, args ...string) {
	f.pending = append([]string{name}, args...)
}
func (f *fakeMac) Stream(...io.WriteCloser) error { return errors.New("not used") }
func (f *fakeMac) ExitCode() (int, error)         { return 0, errors.New("not used") }

func (f *fakeMac) count(tool string) (n int) {
	for _, c := range f.calls {
		if filepath.Base(c[0]) == tool {
			n++
		}
	}
	return n
}

func (f *fakeMac) CombinedOutput() ([]byte, error) {
	f.calls = append(f.calls, f.pending)
	name, args := filepath.Base(f.pending[0]), f.pending[1:]
	switch name {
	case "ditto":
		return f.ditto(args)
	case "sh": // the dmg mount: sh -c SCRIPT sh hdiutil MNT ARCHIVE
		mnt, archive := args[len(args)-2], args[len(args)-1]
		b, err := os.ReadFile(archive)
		if err != nil {
			return nil, err
		}
		app, tag, notarized := parse(b)
		return nil, writeApp(filepath.Join(mnt, app+".app"), tag, notarized)
	case "hdiutil":
		return nil, nil // detach
	case "codesign":
		return f.codesign(args)
	}
	return nil, errors.New("unexpected command " + name)
}

func writeApp(dir, tag, notarized string) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(dir, "tag"), []byte(tag), 0o644); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, "notarized"), []byte(notarized), 0o644)
}

func (f *fakeMac) ditto(args []string) ([]byte, error) {
	if args[0] == "-xk" { // unzip ARCHIVE DIR
		b, err := os.ReadFile(args[1])
		if err != nil {
			return nil, err
		}
		app, tag, notarized := parse(b)
		return nil, writeApp(filepath.Join(args[2], app+".app"), tag, notarized)
	}
	src, dst := args[0], args[1]
	if f.failDittoInto != "" && strings.Contains(dst, f.failDittoInto) {
		return []byte("ditto: no space left on device"), errors.New("exit status 1")
	}
	if f.corruptDittoInto != "" && strings.Contains(dst, f.corruptDittoInto) {
		defer os.WriteFile(filepath.Join(dst, "tag"), []byte("broken"), 0o644)
	}
	return nil, filepath.Walk(src, func(p string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(src, p)
		if info.IsDir() {
			return os.MkdirAll(filepath.Join(dst, rel), 0o755)
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		return os.WriteFile(filepath.Join(dst, rel), b, 0o644)
	})
}

func (f *fakeMac) codesign(args []string) ([]byte, error) {
	path := args[len(args)-1]
	tagBytes, err := os.ReadFile(filepath.Join(path, "tag"))
	if err != nil {
		return []byte("codesign: " + path + ": No such file or directory"), errors.New("exit status 1")
	}
	tag := string(tagBytes)
	switch {
	case args[0] == "--verify":
		for _, a := range args {
			if req, ok := strings.CutPrefix(a, "-R="); ok {
				if req == "notarized" {
					if n, _ := os.ReadFile(filepath.Join(path, "notarized")); string(n) == "yes" {
						return nil, nil
					}
				} else if m := teamRe.FindStringSubmatch(tag); m != nil {
					if want, _ := macsig.Requirement(macsig.StatusDeveloperID, tag, m[1]); req == want {
						return nil, nil
					}
				}
				return []byte("test-requirement: code failed to satisfy specified code requirement(s)\n"), errors.New("exit status 3")
			}
		}
		if tag == "broken" {
			return []byte(path + ": a sealed resource is missing or invalid"), errors.New("exit status 1")
		}
		return nil, nil
	case args[0] == "-dvvv":
		m := teamRe.FindStringSubmatch(tag)
		team := ""
		if m != nil {
			team = m[1]
		}
		return []byte("Authority=" + tag + "\nAuthority=Developer ID Certification Authority\nAuthority=Apple Root CA\nTeamIdentifier=" + team + "\n"), nil
	case args[0] == "-d" && strings.HasPrefix(args[1], "--extract-certificates="):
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

// rig is the install functions wired to fakes, with a counter of downloads.
type rig struct {
	t     *testing.T
	mac   *fakeMac
	body  []byte
	hits  int
	dest  string
	fetch *download.Fetcher
	kind  Kind
}

func newRig(t *testing.T, body []byte, opts ...download.Option) *rig {
	t.Helper()
	r := &rig{t: t, mac: &fakeMac{}, body: body, dest: t.TempDir(), kind: KindZip}
	client := &http.Client{Transport: roundTrip(func(req *http.Request) (*http.Response, error) {
		r.hits++
		return &http.Response{
			StatusCode: 200, ContentLength: int64(len(r.body)),
			Body: io.NopCloser(bytes.NewReader(r.body)), Request: req,
		}, nil
	})}
	perms, err := localstore.NewPermissions()
	require.NoError(t, err)
	r.fetch = download.NewFetcher(afero.NewMemMapFs(), io.Discard, append([]download.Option{
		download.WithHTTPClient(client),
		download.WithStore(localstore.Lazy(filepath.Join(t.TempDir(), "store"), perms)),
	}, opts...)...)
	return r
}

func (r *rig) run(kw map[string]any) (*base.Result, error) {
	var kwargs []starlark.Tuple
	set := func(k string, v starlark.Value) { kwargs = append(kwargs, starlark.Tuple{starlark.String(k), v}) }
	set("dest", starlark.String(r.dest))
	set("label", starlark.String("Acme"))
	for k, v := range kw {
		if k == "__url" {
			continue
		}
		switch x := v.(type) {
		case string:
			set(k, starlark.String(x))
		case bool:
			set(k, starlark.Bool(x))
		}
	}
	a := &appAction{kind: r.kind, executor: r.mac, fetcher: r.fetch, goos: "darwin"}
	u := theURL
	if v, ok := kw["__url"].(string); ok {
		u = v
	}
	return a.module(context.Background()).Call(nil, starlark.Tuple{starlark.String(u)}, kwargs)
}

func (r *rig) tagOf() string {
	b, err := os.ReadFile(filepath.Join(r.dest, "Acme.app", "tag"))
	require.NoError(r.t, err)
	return string(b)
}

func (r *rig) noLeftovers() {
	entries, err := os.ReadDir(r.dest)
	require.NoError(r.t, err)
	for _, e := range entries {
		assert.NotContains(r.t, e.Name(), ".starcm-", "scratch left in dest")
	}
}

const theURL = "https://vendor.example.com/dl/Acme.zip"

func msg(r *base.Result) string { return *r.Message }

func TestInstallPinned(t *testing.T) {
	body := zipOf("Acme", acme, "yes")
	r := newRig(t, body)
	args := map[string]any{"signer": acme, "sha256": sumOf(body)}
	call := func() (*base.Result, error) { return r.run(withURL(args)) }

	res, err := call()
	require.NoError(t, err)
	assert.True(t, res.Changed)
	assert.Contains(t, msg(res), "was: not installed")
	assert.Contains(t, msg(res), "notarized: true")
	assert.Equal(t, acme, r.tagOf())
	r.noLeftovers()
	assert.Equal(t, 1, r.hits)

	// Second run: the installed app passes, so nothing is fetched or copied.
	dittos := r.mac.count("ditto")
	res, err = call()
	require.NoError(t, err)
	assert.False(t, res.Changed)
	assert.Contains(t, msg(res), "already installed")
	assert.Equal(t, 1, r.hits, "no second download")
	assert.Equal(t, dittos, r.mac.count("ditto"), "nothing copied")

	// A modified app fails codesign --verify and is replaced.
	require.NoError(t, os.WriteFile(filepath.Join(r.dest, "Acme.app", "tag"), []byte("broken"), 0o644))
	res, err = call()
	require.NoError(t, err)
	assert.True(t, res.Changed)
	assert.Contains(t, msg(res), "sealed resource")
	assert.Equal(t, acme, r.tagOf())
	r.noLeftovers()
}

func withURL(m map[string]any) map[string]any {
	out := map[string]any{}
	for k, v := range m {
		out[k] = v
	}
	out["__url"] = theURL
	return out
}

func TestReplacesAppSignedBySomeoneElse(t *testing.T) {
	body := zipOf("Acme", acme, "yes")
	r := newRig(t, body)
	require.NoError(t, writeApp(filepath.Join(r.dest, "Acme.app"), evil, "yes"))
	res, err := r.run(withURL(map[string]any{"signer": acme, "sha256": sumOf(body)}))
	require.NoError(t, err)
	assert.True(t, res.Changed)
	assert.Contains(t, msg(res), "signed by")
	assert.Equal(t, acme, r.tagOf())
	r.noLeftovers()
}

func TestWrongSignerRefusedAndDestUntouched(t *testing.T) {
	body := zipOf("Acme", acme, "yes")

	// Nothing installed yet: nothing appears.
	r := newRig(t, body)
	_, err := r.run(withURL(map[string]any{"signer": other, "sha256": sumOf(body)}))
	require.ErrorContains(t, err, `signed by "`+acme+`", not the expected "`+other+`"`)
	entries, _ := os.ReadDir(r.dest)
	assert.Empty(t, entries)

	// An existing good app survives a refused replacement.
	r = newRig(t, body)
	require.NoError(t, writeApp(filepath.Join(r.dest, "Acme.app"), acme, "yes"))
	_, err = r.run(withURL(map[string]any{"signer": other, "sha256": sumOf(body)}))
	require.Error(t, err)
	assert.Equal(t, acme, r.tagOf())
	r.noLeftovers()
}

func TestWrongSHA256Refused(t *testing.T) {
	r := newRig(t, zipOf("Acme", acme, "yes"))
	_, err := r.run(withURL(map[string]any{"signer": acme, "sha256": strings.Repeat("0", 64)}))
	require.Error(t, err)
	entries, _ := os.ReadDir(r.dest)
	assert.Empty(t, entries)
	assert.Zero(t, r.mac.count("ditto"), "nothing unpacked")
}

func TestFailedCopyKeepsOldApp(t *testing.T) {
	body := zipOf("Acme", acme, "yes")
	r := newRig(t, body)
	require.NoError(t, writeApp(filepath.Join(r.dest, "Acme.app"), "broken", "yes"))
	r.mac.failDittoInto = ".starcm-new-"
	_, err := r.run(withURL(map[string]any{"signer": acme, "sha256": sumOf(body)}))
	require.ErrorContains(t, err, "no space left")
	assert.Equal(t, "broken", r.tagOf(), "the old app is still there")
	r.noLeftovers()
}

func TestFloatingURLIsUnpinnedAndSignatureGated(t *testing.T) {
	body := dmgOf("Acme", acme, "yes") // also covers the disk image path
	r := newRig(t, body)
	r.kind = KindDMG
	res, err := r.run(withURL(map[string]any{"signer": acme}))
	require.NoError(t, err)
	assert.True(t, res.Changed)
	assert.Equal(t, acme, r.tagOf())

	res, err = r.run(withURL(map[string]any{"signer": acme}))
	require.NoError(t, err)
	assert.False(t, res.Changed)
	assert.Equal(t, 1, r.hits)

	// The same floating URL serving someone else's app is refused.
	r = newRig(t, dmgOf("Acme", evil, "yes"))
	r.kind = KindDMG
	_, err = r.run(withURL(map[string]any{"signer": acme}))
	require.ErrorContains(t, err, "not the expected")
	entries, _ := os.ReadDir(r.dest)
	assert.Empty(t, entries)
}

func TestNotarizationIsOptionalUnlessRequired(t *testing.T) {
	body := zipOf("Acme", acme, "no")
	r := newRig(t, body)
	res, err := r.run(withURL(map[string]any{"signer": acme, "sha256": sumOf(body)}))
	require.NoError(t, err)
	assert.Contains(t, msg(res), "notarized: false")

	r = newRig(t, body)
	_, err = r.run(withURL(map[string]any{"signer": acme, "sha256": sumOf(body), "require_notarized": true}))
	require.ErrorContains(t, err, "not notarized")
	entries, _ := os.ReadDir(r.dest)
	assert.Empty(t, entries)
}

func TestOptOutOfSignature(t *testing.T) {
	body := zipOf("Acme", evil, "no") // signer is ignored when opted out
	r := newRig(t, body)
	kw := map[string]any{"require_signature": false, "sha256": sumOf(body)}
	res, err := r.run(withURL(kw))
	require.NoError(t, err)
	assert.True(t, res.Changed)
	assert.Contains(t, msg(res), "signature not verified")
	res, err = r.run(withURL(kw))
	require.NoError(t, err)
	assert.False(t, res.Changed)
	assert.Zero(t, r.mac.count("codesign"), "no signature was ever read")
}

func TestWhatIfFetchesNothing(t *testing.T) {
	body := zipOf("Acme", acme, "yes")
	r := newRig(t, body)
	a := &appAction{kind: KindZip, executor: r.mac, fetcher: r.fetch, goos: "darwin"}
	res, err := a.module(context.Background()).Call(nil, nil, []starlark.Tuple{
		{starlark.String("source"), starlark.String(theURL)}, {starlark.String("dest"), starlark.String(r.dest)},
		{starlark.String("signer"), starlark.String(acme)}, {starlark.String("sha256"), starlark.String(sumOf(body))},
		{starlark.String("label"), starlark.String("Acme")}, {starlark.String("what_if"), starlark.True},
	})
	require.NoError(t, err)
	assert.True(t, res.Changed)
	assert.Contains(t, msg(res), "would install")
	assert.Zero(t, r.hits)
}

func TestCorruptCopyIsNeverInstalled(t *testing.T) {
	body := zipOf("Acme", acme, "yes")
	r := newRig(t, body)
	require.NoError(t, writeApp(filepath.Join(r.dest, "Acme.app"), "broken", "yes"))
	r.mac.corruptDittoInto = ".starcm-new-"
	_, err := r.run(withURL(map[string]any{"signer": acme, "sha256": sumOf(body)}))
	require.ErrorContains(t, err, "does not match signer")
	assert.Equal(t, "broken", r.tagOf(), "the old app was not replaced by the bad copy")
	r.noLeftovers()
}

func TestHTTPNeedsTheFlag(t *testing.T) {
	body := zipOf("Acme", acme, "yes")
	httpURL := "http://mirror.internal/Acme.zip"
	for name, pin := range map[string]map[string]any{
		"pinned":   {"signer": acme, "sha256": sumOf(body), "__url": httpURL},
		"floating": {"signer": acme, "__url": httpURL},
	} {
		t.Run(name+" refused by default", func(t *testing.T) {
			r := newRig(t, body)
			_, err := r.run(pin)
			require.ErrorContains(t, err, "--allow-insecure-http")
			assert.Zero(t, r.hits, "nothing was fetched")
			entries, _ := os.ReadDir(r.dest)
			assert.Empty(t, entries)
		})
		t.Run(name+" allowed with the flag", func(t *testing.T) {
			r := newRig(t, body, download.AllowInsecureHTTP(true))
			res, err := r.run(pin)
			require.NoError(t, err)
			assert.True(t, res.Changed)
			assert.Equal(t, acme, r.tagOf())
		})
	}
	// The signature is still checked over http.
	r := newRig(t, zipOf("Acme", evil, "yes"), download.AllowInsecureHTTP(true))
	_, err := r.run(map[string]any{"signer": acme, "__url": httpURL})
	require.ErrorContains(t, err, "not the expected")
}

// fileURL is a file:// source for a path.
func fileURL(p string) string {
	p = filepath.ToSlash(p)
	if !strings.HasPrefix(p, "/") {
		p = "/" + p // C:/x becomes /C:/x
	}
	return "file://" + p
}

func TestFileSources(t *testing.T) {
	// A local disk image, pinned by sha256 (no network at all).
	body := dmgOf("Acme", acme, "yes")
	r := newRig(t, body)
	r.kind = KindDMG
	img := filepath.Join(t.TempDir(), "Acme.dmg")
	require.NoError(t, os.WriteFile(img, body, 0o644))
	res, err := r.run(map[string]any{"__url": fileURL(img), "signer": acme, "sha256": sumOf(body)})
	require.NoError(t, err)
	assert.True(t, res.Changed)
	assert.Equal(t, acme, r.tagOf())
	assert.Zero(t, r.hits, "a file:// source is never fetched")

	// A wrong sha256 on a local file is refused.
	r = newRig(t, body)
	r.kind = KindDMG
	_, err = r.run(map[string]any{"__url": fileURL(img), "signer": acme, "sha256": strings.Repeat("0", 64)})
	require.ErrorContains(t, err, "not the expected")
	entries, _ := os.ReadDir(r.dest)
	assert.Empty(t, entries)

	// A relative path, a host, or a missing file is refused.
	for _, bad := range []string{"file://relative/Acme.dmg", "file://host/Acme.dmg", fileURL(filepath.Join(t.TempDir(), "nope.dmg"))} {
		r = newRig(t, body)
		r.kind = KindDMG
		_, err = r.run(map[string]any{"__url": bad, "signer": acme})
		assert.Error(t, err, bad)
	}
}

func TestFormatIsAsserted(t *testing.T) {
	// zip bytes given to install_mac_dmg, and a dmg given to install_mac_zip
	r := newRig(t, zipOf("Acme", acme, "yes"))
	r.kind = KindDMG
	_, err := r.run(withURL(map[string]any{"signer": acme}))
	require.ErrorContains(t, err, "is not a dmg (it looks like a zip); use install_mac_zip")

	r = newRig(t, dmgOf("Acme", acme, "yes"))
	r.kind = KindZip
	_, err = r.run(withURL(map[string]any{"signer": acme}))
	require.ErrorContains(t, err, "is not a zip (it looks like a dmg); use install_mac_dmg")
	entries, _ := os.ReadDir(r.dest)
	assert.Empty(t, entries)
}

func TestInstallMacApp(t *testing.T) {
	src := filepath.Join(t.TempDir(), "Acme.app")
	require.NoError(t, writeApp(src, acme, "yes"))
	r := newRig(t, nil)
	r.kind = KindApp
	res, err := r.run(map[string]any{"__url": fileURL(src), "signer": acme})
	require.NoError(t, err)
	assert.True(t, res.Changed)
	assert.Equal(t, acme, r.tagOf())
	r.noLeftovers()

	res, err = r.run(map[string]any{"__url": fileURL(src), "signer": acme})
	require.NoError(t, err)
	assert.False(t, res.Changed)

	// Someone else's app, or the wrong signer, is refused; dest untouched.
	r = newRig(t, nil)
	r.kind = KindApp
	_, err = r.run(map[string]any{"__url": fileURL(src), "signer": other})
	require.ErrorContains(t, err, "not the expected")
	entries, _ := os.ReadDir(r.dest)
	assert.Empty(t, entries)

	// A bundle source must be a file://...app, and there is no opt-out.
	_, err = r.run(map[string]any{"__url": "https://example.com/Acme.app", "signer": acme})
	require.Error(t, err)
	_, err = r.run(map[string]any{"__url": fileURL(src), "signer": acme, "require_signature": false})
	require.Error(t, err, "install_mac_app has no require_signature argument")
}
