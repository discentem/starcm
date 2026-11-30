# install_app

[← All functions](../README.md)

Use `install_app` to install a macOS `.app` from a vendor's `.dmg` or `.zip`,
only if it's signed, through Apple, by the developer you name. It is
**idempotent on the signature**: if the installed copy already passes the
checks of [check_mac_signature](check_mac_signature.md), nothing is fetched
and `changed` is `False`. A missing, modified or differently signed copy is
replaced.

## Syntax

```python
load("starcm", "install_app")

install_app(
    "https://release.files.ghostty.org/1.4.0/Ghostty.dmg",   # url, required (https or s3)
    app               = "Ghostty",                            # optional: bundle name, defaults to label
    signer            = "Developer ID Application: Mitchell Hashimoto (24VZTF6M5V)",  # required
    sha256            = "3a02075d...",     # optional: pin one build (or signature = "...sig")
    require_signature = True,    # default; False needs sha256 or signature and no signer
    require_notarized = False,   # default: notarization is reported, not enforced
    dest              = "/Applications",
    label             = "Ghostty",         # required; also the bundle name unless app is given
)
```

## Signature and notarization

By default the code signature is verified: `signer` is required and must be a
full `Developer ID Application: Name (TEAMID)` certificate name. Leaving it
out is an error, not an opt-out.

To install software that isn't Developer ID signed, opt out explicitly with
`require_signature = False`. Then `sha256` or `signature` is required, so the
download is still verified against something, and `signer` must not be given.
Without a signature to check, an app that exists at `dest` counts as
installed; nothing detects later modification. Notarization is
optional: `message` always says whether the app is notarized, and
`require_notarized = True` makes it a condition (offline, or for an app Apple
hasn't notarized, it then fails).

## How it works

1. If `dest/<app>.app` satisfies the signer requirement (Apple anchor,
   Developer ID chain, exact name and Team ID, unmodified; notarized too if
   `require_notarized = True`), stop:
   `changed = False`.
2. Fetch, with the same machinery as [download](download.md): the shared HTTP
   client and the [local store](download.md#the-local-store). With `sha256` or
   `signature` the file is checked against that pin. Without either, the URL
   is a floating "latest" (https only, no redirects to http): the file is
   stored under its own sha256, fetched again on every run that needs it, and
   the code signature is the only trust anchor.
3. Unpack into a private directory. The format comes from the file's
   bytes (zip or disk image), so URLs needn't end in an extension.
4. Verify the **staged** copy. A mismatch stops the run before `dest` is
   touched.
5. Copy next to the final path, verify again, then swap with renames, so a
   failure leaves the previous app in place.

`what_if` reports what would be installed without fetching anything.

## Returns

A [starcm_result](../common-functionality.md#starcm_result) whose `value` is
the same `mac_signature` struct `check_mac_signature` returns, and whose
`message` says why a reinstall was needed.

## Examples

The example that installs needs a real app, a Mac and the network, so it is
shown here but not run in CI. [tests/integration/macos/install_app.md](../../tests/integration/macos/install_app.md)
installs real signed apps in the macOS Install workflow. The refusals below
run on Linux, macOS and Windows; where a check comes after the platform
check, Linux and Windows fail with `install_app() only works on macOS`
instead.

### Install an app from its vendor

With `sha256` the download is pinned to one build. Without it the URL is a
floating "latest" and the signature is the only trust anchor. Running it
again changes nothing once the installed app passes the signer check.

```python
# examples/install_app/install.star
load("starcm", "install_app")

# Ghostty 1.4.0 from its vendor. sha256 pins this exact build; signer says who
# must have signed the app inside it. Both must hold.
r = install_app(
    "https://release.files.ghostty.org/1.4.0/Ghostty.dmg",
    sha256 = "3a02075dbd24318d778426af41dee5507d53ecc4578ede96912ec9ce6d18d3e8",
    signer = "Developer ID Application: Mitchell Hashimoto (24VZTF6M5V)",
    label  = "Ghostty",
)
print("changed=%s" % r.changed)
```

Run it with `starcm install.star`. The first run installs the app and prints
what `install_app` reports; the run after it finds a validly signed app and
changes nothing. This is real output (not run by CI, which has no Mac with
network access in `docs/`; the macOS Install workflow runs the same flow):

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

### A signer is required

Leaving `signer` out isn't an opt-out.

These examples run in a scratch copy of
[examples/install_app/](../../examples/install_app).

```scrut
$ cp -R "$TESTDIR/../../examples/install_app/." "$TMPDIR" && cd "$TMPDIR"
```

```python
# examples/install_app/missing_signer.star
load("starcm", "install_app")

install_app("https://example.com/Agent.dmg", sha256 = "0" * 64, label = "Agent")
```

```scrut
$ starcm missing_signer.star 2>&1
Traceback (most recent call last):
  missing_signer.star:3:12: in <toplevel>
Error in install_app: install_app(label="Agent"): signer must name the certificate with its Team ID, e.g. "Developer ID Application: Example Corp (ABCDE12345)", not ""; to install unsigned software, pass require_signature = False and pin it with sha256
[1]
```

### Opting out of the signature needs a pin

```python
# examples/install_app/opt_out_needs_pin.star
load("starcm", "install_app")

install_app("https://example.com/Agent.dmg", require_signature = False, label = "Agent")
```

```scrut
$ starcm opt_out_needs_pin.star 2>&1
Traceback (most recent call last):
  opt_out_needs_pin.star:3:12: in <toplevel>
Error in install_app: install_app\(label="Agent"\): (with require_signature = False, pass sha256 or signature so something is verified|install_app\(\) only works on macOS) (regex)
[1]
```

### A signer and require_signature = False contradict

```python
# examples/install_app/signer_with_opt_out.star
load("starcm", "install_app")

install_app(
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
  signer_with_opt_out.star:3:12: in <toplevel>
Error in install_app: install_app(label="Agent"): signer is set but require_signature is False
[1]
```

### Install over http, for a mirror or a test

`install_app` refuses `http://` URLs unless starcm runs with
[--allow-insecure-http](../cli.md#--allow-insecure-http). Nothing on the wire
is protected then, so the pin or the code signature is all that protects what
gets installed. This example installs a tiny unsigned app, `Hello.app`, from
the local test server on port 8000 (CI starts one with
`python3 -m http.server 8000 --bind 127.0.0.1`). Without a signature to
check, `sha256` is what verifies it.

```python
# examples/install_app/hello.star
load("starcm", "install_app", "vars")

# Hello.zip holds a tiny unsigned app, so there's no signature to check: the
# sha256 pin is what verifies it. It's served over plain http by the test
# server, which install_app only accepts under --allow-insecure-http.
r = install_app(
    "http://localhost:8000/examples/install_app/files/Hello.zip",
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
Error in install_app: install_app\(label="Hello"\): (url must be https \(or s3\), not "http://localhost:8000/examples/install_app/files/Hello.zip"; http is refused unless starcm runs with --allow-insecure-http|install_app\(\) only works on macOS) (regex)
```

With it, the app is installed, and a second run changes nothing. On Linux and
Windows the same call fails because `install_app` only works on macOS.

```scrut
$ starcm --allow-insecure-http --store-dir "$TMPDIR/store" --var dest="$TMPDIR/apps" hello.star 2>&1 | grep -E '^(changed|Error)'
(changed=True|Error in install_app: install_app\(label="Hello"\): install_app\(\) only works on macOS) (regex)
```

```scrut
$ starcm --allow-insecure-http --store-dir "$TMPDIR/store" --var dest="$TMPDIR/apps" hello.star 2>&1 | grep -E '^(changed|Error)'
(changed=False|Error in install_app: install_app\(label="Hello"\): install_app\(\) only works on macOS) (regex)
```

The installed bundle is complete (checked on macOS only, since nothing is
installed elsewhere):

```scrut
$ if [ "$(uname -s)" = Darwin ]; then cat "$TMPDIR/apps/Hello.app/Contents/MacOS/hello" | tail -1; else echo 'echo hello'; fi
echo hello
```

### The URL must be https

```python
# examples/install_app/http_url.star
load("starcm", "install_app")

install_app(
    "http://example.com/Agent.dmg",
    signer = "Developer ID Application: Example Corp (ABCDE12345)",
    label  = "Agent",
)
```

```scrut
$ starcm http_url.star 2>&1
Traceback (most recent call last):
  http_url.star:3:12: in <toplevel>
Error in install_app: install_app\(label="Agent"\): (url must be https \(or s3\), not "http://example.com/Agent.dmg"; http is refused unless starcm runs with --allow-insecure-http|install_app\(\) only works on macOS) (regex)
[1]
```
