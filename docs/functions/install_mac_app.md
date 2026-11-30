# install_mac_app, install_mac_dmg and install_mac_zip

[← All functions](../README.md)

Use these to install a macOS `.app` only if it's signed, through Apple, by the
developer you name. They differ only in where the app comes from:

| Function | `source` is |
| --- | --- |
| `install_mac_app` | a `.app` on this Mac: `file:///path/to/Thing.app` |
| `install_mac_dmg` | a disk image: an `https://` address, or `file:///path/to/Thing.dmg` |
| `install_mac_zip` | a zip archive: an `https://` address, or `file:///path/to/Thing.zip` |

All three are **idempotent on the signature**: if the installed copy already
passes the checks of [check_mac_signature](check_mac_signature.md), nothing is
fetched and `changed` is `False`. A missing, modified or differently signed
copy is replaced. [is_signed_by](is_signed_by.md) asks the same question as a
plain `True` or `False`, to use in `not_if`.

## Syntax

```python
load("starcm", "install_mac_app", "install_mac_dmg", "install_mac_zip")

install_mac_dmg(
    "https://release.files.ghostty.org/1.4.0/Ghostty.dmg",   # source, required
    signer            = "Developer ID Application: Mitchell Hashimoto (24VZTF6M5V)",  # required
    sha256            = "3a02075d...",   # optional: pin one build (or signature = "...sig")
    app               = "Ghostty",       # optional: the bundle's name, defaults to label
    require_notarized = False,           # default: notarization is reported, not enforced
    require_signature = True,            # default; False needs sha256 or signature and no signer
    dest              = "/Applications",
    label             = "Ghostty",       # required; also the bundle name unless app is given
)

install_mac_zip("https://downloads.1password.com/mac/1Password.zip", signer = "...", label = "1Password")
install_mac_app("file:///Users/me/Downloads/Hello.app", signer = "...", label = "Hello")
```

`install_mac_app` takes only `source`, `signer`, `require_notarized` and
`dest`. A bundle can't be pinned by hash, and nothing else would verify it,
so `signer` is always required.

## Sources

`source` is always the first argument:

- `https://...` is fetched with the same machinery as [download](download.md):
  the shared HTTP client and the [local store](download.md#the-local-store).
  `s3://bucket/key` works the same way.
- `http://...` is refused unless starcm runs with
  [--allow-insecure-http](../cli.md#--allow-insecure-http). A redirect from
  https to http is refused either way.
- `file:///absolute/path` is read from this Mac. It needs an absolute path
  (three slashes), and nothing is fetched. `sha256` still pins it.

With `sha256` or `signature` a download is checked against that pin. Without
either, an `https://` source is a floating "latest": it is stored under its
own sha256, fetched again whenever the app needs installing, and the code
signature is the only trust anchor.

The format is read from the file's bytes, not its name, so a URL like
`https://discord.com/api/download?platform=osx` works. The function you call
also asserts it: giving zip bytes to `install_mac_dmg` is an error that names
`install_mac_zip`.

## Signature and notarization

By default the code signature is verified: `signer` is required and must be a
full `Developer ID Application: Name (TEAMID)` certificate name. Leaving it
out is an error, not an opt-out.

To install software that isn't Developer ID signed, opt out explicitly with
`require_signature = False` (`install_mac_dmg` and `install_mac_zip` only).
Then `sha256` or `signature` is required, so the download is still verified
against something, and `signer` must not be given. Without a signature to
check, an app that exists at `dest` counts as installed; nothing detects later
modification.

Notarization is optional: `message` always says whether the app is notarized,
and `require_notarized = True` makes it a condition (offline, or for an app
Apple hasn't notarized, it then fails).

## How it works

1. If `dest/<app>.app` satisfies the signer requirement (Apple anchor,
   Developer ID chain, exact name and Team ID, unmodified; notarized too if
   `require_notarized = True`), stop: `changed = False`.
2. Get the app into a private staging directory: copy a `file://` bundle,
   or fetch the archive and unpack it with `ditto` or `hdiutil`, which keep
   what a code signature covers (symlinks, extended attributes).
3. Verify the **staged** copy. A mismatch stops the run before `dest` is
   touched.
4. Copy next to the final path, verify again, then swap with renames, so a
   failure leaves the previous app in place.

`what_if` reports what would be installed without fetching anything.

## Returns

A [starcm_result](../common-functionality.md#starcm_result) whose `value` is
the same `mac_signature` struct `check_mac_signature` returns, and whose
`message` says why a reinstall was needed.

## Examples

The example that installs a real vendor app needs a Mac and the network, so
it is shown here but not run in CI.
[tests/integration/macos/install_mac_app.md](../../tests/integration/macos/install_mac_app.md)
installs real signed apps in the macOS Install workflow. The rest run on
Linux, macOS and Windows; where a check comes after the platform check,
Linux and Windows fail with `install_mac_dmg() only works on macOS` instead.

### Install an app from its vendor

With `sha256` the download is pinned to one build. Without it the URL is a
floating "latest" and the signature is the only trust anchor.

```python
# examples/install_mac_app/install.star
load("starcm", "install_mac_dmg")

# Ghostty 1.4.0 from its vendor. sha256 pins this exact build; signer says who
# must have signed the app inside it. Both must hold.
r = install_mac_dmg(
    "https://release.files.ghostty.org/1.4.0/Ghostty.dmg",
    sha256 = "3a02075dbd24318d778426af41dee5507d53ecc4578ede96912ec9ce6d18d3e8",
    signer = "Developer ID Application: Mitchell Hashimoto (24VZTF6M5V)",
    label  = "Ghostty",
)
print("changed=%s" % r.changed)
```

Run it with `starcm install.star`. The first run installs the app and prints
`changed=True`; the run after it finds a validly signed app and changes
nothing. This is real output:

```text
$ starcm install.star
changed=True

$ starcm install.star
changed=False
```

The result's `message` says which case it was:

```text
installed /Applications/Ghostty.app, signed by "Developer ID Application: Mitchell Hashimoto (24VZTF6M5V)" (notarized: true; was: not installed)
/Applications/Ghostty.app is already installed, signed by "Developer ID Application: Mitchell Hashimoto (24VZTF6M5V)" (notarized: true)
```

A copy that was modified, or signed by someone else, is replaced, and `was:`
says why: `(notarized: true; was: signed by "<other signer>", not the expected "<signer>")`.

These examples run in a scratch copy of
[examples/install_mac_app/](../../examples/install_mac_app).

```scrut
$ cp -R "$TESTDIR/../../examples/install_mac_app/." "$TMPDIR" && cd "$TMPDIR"
```

### A signer is required

Leaving `signer` out isn't an opt-out.

```python
# examples/install_mac_app/missing_signer.star
load("starcm", "install_mac_dmg")

install_mac_dmg("https://example.com/Agent.dmg", sha256 = "0" * 64, label = "Agent")
```

```scrut
$ starcm missing_signer.star 2>&1
Traceback (most recent call last):
  missing_signer.star:3:16: in <toplevel>
Error in install_mac_dmg: install_mac_dmg(label="Agent"): signer must name the certificate with its Team ID, e.g. "Developer ID Application: Example Corp (ABCDE12345)", not ""; to install unsigned software, pass require_signature = False and pin it with sha256
[1]
```

### Opting out of the signature needs a pin

```python
# examples/install_mac_app/opt_out_needs_pin.star
load("starcm", "install_mac_dmg")

install_mac_dmg("https://example.com/Agent.dmg", require_signature = False, label = "Agent")
```

```scrut
$ starcm opt_out_needs_pin.star 2>&1
Traceback (most recent call last):
  opt_out_needs_pin.star:3:16: in <toplevel>
Error in install_mac_dmg: install_mac_dmg\(label="Agent"\): (with require_signature = False, pass sha256 or signature so something is verified|install_mac_dmg\(\) only works on macOS) (regex)
[1]
```

### A signer and require_signature = False contradict

```python
# examples/install_mac_app/signer_with_opt_out.star
load("starcm", "install_mac_dmg")

install_mac_dmg(
    "https://example.com/Agent.dmg",
    sha256 = "0" * 64,
    signer = "Developer ID Application: Example Corp (ABCDE12345)",
    require_signature = False,
    label = "Agent",
)
```

```scrut
$ starcm signer_with_opt_out.star 2>&1
Traceback (most recent call last):
  signer_with_opt_out.star:3:16: in <toplevel>
Error in install_mac_dmg: install_mac_dmg(label="Agent"): signer is set but require_signature is False
[1]
```

### http is refused by default

```python
# examples/install_mac_app/http_url.star
load("starcm", "install_mac_dmg")

install_mac_dmg(
    "http://example.com/Agent.dmg",
    signer = "Developer ID Application: Example Corp (ABCDE12345)",
    label  = "Agent",
)
```

```scrut
$ starcm http_url.star 2>&1
Traceback (most recent call last):
  http_url.star:3:16: in <toplevel>
Error in install_mac_dmg: install_mac_dmg\(label="Agent"\): (source must be an https:// address or a file:// path, not "http://example.com/Agent.dmg"; http is refused unless starcm runs with --allow-insecure-http|install_mac_dmg\(\) only works on macOS) (regex)
[1]
```

### A file:// path must be absolute

```python
# examples/install_mac_app/relative_file.star
load("starcm", "install_mac_app")

install_mac_app(
    "file://Downloads/Hello.app",
    signer = "Developer ID Application: Example Corp (ABCDE12345)",
    label  = "Hello",
)
```

```scrut
$ starcm relative_file.star 2>&1
Traceback (most recent call last):
  relative_file.star:3:16: in <toplevel>
Error in install_mac_app: install_mac_app\(label="Hello"\): (a file:// source needs an absolute path, like file:///Users/me/Thing.dmg, not "file://Downloads/Hello.app"|install_mac_app\(\) only works on macOS) (regex)
[1]
```

### Install over http, for a mirror or a test

[--allow-insecure-http](../cli.md#--allow-insecure-http) lets a source use
`http://`. Nothing on the wire is protected then, so the pin or the code
signature is all that protects what gets installed. This example installs a
tiny unsigned app, `Hello.app`, from the local test server on port 8000 (CI
starts one with `python3 -m http.server 8000 --bind 127.0.0.1`). Without a
signature to check, `sha256` is what verifies it.

```python
# examples/install_mac_app/hello.star
load("starcm", "install_mac_zip", "vars")

# Hello.zip holds a tiny unsigned app, so there's no signature to check: the
# sha256 pin is what verifies it. It's served over plain http by the test
# server, which install_mac_zip only accepts under --allow-insecure-http.
r = install_mac_zip(
    "http://localhost:8000/examples/install_mac_app/files/Hello.zip",
    sha256 = "faf45b9af47191476d51349c15dc7a7c4a258cc141f36d017de72ccc7a3a5ca7",
    require_signature = False,
    dest = vars["dest"],
    label = "Hello",
)
print("changed=%s" % r.changed)
```

Without the flag it is refused, before anything is fetched:

```scrut
$ starcm --store-dir "$TMPDIR/store" --var dest="$TMPDIR/apps" hello.star 2>&1 | grep '^Error'
Error in install_mac_zip: install_mac_zip\(label="Hello"\): (source must be an https:// address or a file:// path, not "http://localhost:8000/examples/install_mac_app/files/Hello.zip"; http is refused unless starcm runs with --allow-insecure-http|install_mac_zip\(\) only works on macOS) (regex)
```

With it, the app is installed, and a second run changes nothing. On Linux and
Windows the same call fails because these functions only work on macOS.

```scrut
$ starcm --allow-insecure-http --store-dir "$TMPDIR/store" --var dest="$TMPDIR/apps" hello.star 2>&1 | grep -E '^(changed|Error)'
(changed=True|Error in install_mac_zip: install_mac_zip\(label="Hello"\): install_mac_zip\(\) only works on macOS) (regex)
```

```scrut
$ starcm --allow-insecure-http --store-dir "$TMPDIR/store" --var dest="$TMPDIR/apps" hello.star 2>&1 | grep -E '^(changed|Error)'
(changed=False|Error in install_mac_zip: install_mac_zip\(label="Hello"\): install_mac_zip\(\) only works on macOS) (regex)
```

The installed bundle is complete (checked on macOS only, since nothing is
installed elsewhere):

```scrut
$ if [ "$(uname -s)" = Darwin ]; then tail -1 "$TMPDIR/apps/Hello.app/Contents/MacOS/hello"; else echo 'echo hello'; fi
echo hello
```

### The function asserts the format

`Hello.zip` is a zip, so `install_mac_dmg` refuses it and names the right
function.

```python
# examples/install_mac_app/wrong_format.star
load("starcm", "install_mac_dmg")

# Hello.zip is a zip, so asking install_mac_dmg for it is a mistake.
install_mac_dmg(
    "http://localhost:8000/examples/install_mac_app/files/Hello.zip",
    sha256 = "faf45b9af47191476d51349c15dc7a7c4a258cc141f36d017de72ccc7a3a5ca7",
    require_signature = False,
    label = "Hello",
)
```

```scrut
$ starcm --allow-insecure-http --store-dir "$TMPDIR/store" --var dest="$TMPDIR/wrong" wrong_format.star 2>&1 | grep '^Error'; ls "$TMPDIR/wrong" 2>/dev/null | wc -l | tr -d ' '
(Error in install_mac_dmg: install_mac_dmg\(label="Hello"\): .*Hello\.zip is not a dmg \(it looks like a zip\); use install_mac_zip|Error in install_mac_dmg: install_mac_dmg\(label="Hello"\): install_mac_dmg\(\) only works on macOS) (regex)
0
```

### Install an app that's already on disk

`file://` plus an absolute path. The same signer rules apply, and a copy that
doesn't match is refused before anything is installed.

```python
# examples/install_mac_app/local_app.star
load("starcm", "install_mac_app", "vars")

# Install a .app that is already on disk. dest defaults to /Applications.
r = install_mac_app(
    "file://" + vars["app"],
    signer = vars["signer"],
    dest   = vars["dest"],
    label  = "Hello",
)
print("changed=%s" % r.changed)
```

```scrut
$ mkdir -p "$TMPDIR/src/Hello.app/Contents" && echo x > "$TMPDIR/src/Hello.app/Contents/f" && starcm --var app="$TMPDIR/src/Hello.app" --var signer="Developer ID Application: Example Corp (ABCDE12345)" --var dest="$TMPDIR/local" local_app.star 2>&1 | grep '^Error'; ls "$TMPDIR/local" 2>/dev/null | wc -l | tr -d ' '
(Error in install_mac_app: install_mac_app\(label="Hello"\): .*Hello\.app: (code object is not signed at all|codesign --verify.*)|Error in install_mac_app: install_mac_app\(label="Hello"\): install_mac_app\(\) only works on macOS) (regex)
0
```
