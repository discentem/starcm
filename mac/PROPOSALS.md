# What starcm should grow so these configs stop being wonky

The wonky parts of `lib/apps.star` / `apps.star`, and the module that would remove each.

## 1. DONE: `install_mac_app` / `install_mac_dmg` / `install_mac_zip` built-ins (functions/macapp)
(Implemented; the text below is the original proposal.)
Today `install_mac_pkg` / `install_remote_mac_pkg` only handle `.pkg`, but nearly every
Mac app ships as `.dmg` or `.zip`. We hand-roll fetch → mount → ditto → codesign → ditto in
`lib/apps.star` plus a shell script. Proposed:

```python
mac_app(
    name   = "Ghostty",                       # -> /Applications/Ghostty.app
    url    = "https://release.files.ghostty.org/1.4.0/Ghostty.dmg",
    sha256 = "...",                           # optional: pin one build
    signer = "Developer ID Application: Mitchell Hashimoto (24VZTF6M5V)",
    label  = "ghostty",
)
```
Semantics: skip entirely if the installed app satisfies the signer requirement
(idempotence keyed on *signature*, not "file exists"); otherwise fetch, unpack (dmg/zip),
verify the staged copy, atomically swap into place, re-verify. Handles quarantine xattr,
dmg license prompts, and a running app (quit/relaunch option). Same `starcm_result`.

## 2. `download` without a hash: trust-by-signer
`download` requires `sha256` or a starcm `signature`, so vendor "latest" URLs (Discord,
1Password, Spotify, VS Code, WhatsApp) can't use it; we shell out to `curl`. Proposal:
`download(url=..., signer=...)` for `.app/.dmg/.zip/.pkg`: the file is stored under its
own sha256 (like `install_remote_mac_pkg`) and accepted only if the code inside verifies.

## 3. DONE (as `is_signed_by`): non-fatal signature check
`check_mac_signature` stops the run on mismatch, so it can't drive `not_if`. We call raw
`codesign -R=...` via `exec` instead. Proposal: `check_mac_signature(..., check = False)`
returning a `starcm_result` (`success=False` on mismatch), usable directly as `not_if`.
Also let `signer` accept just `team_id = "24VZTF6M5V"` (stabler than the display name).

## 4. `dmg` support in `extract`
`extract` handles `.zip/.tar.gz/.tgz` only. A `.dmg` mode (attach read-only, copy, detach
in a `defer`-style guard) removes `stage_app.sh`.

## 5. Small ergonomics
- `exec(..., not_if = <result>)` already works, but `exec` has no `creates=`/`unless_path=`
  style guard; add `creates = "/path"` to skip when a path exists.
- `file(source=..)` from `extract` results needs `value[0]`; let `extract(..., members=[x])`
  return a dict `{member: path}`.
- `vars.get` is good; a `vars.bool("x")` / `required("x")` avoids string compares.
- `lib/` helpers need a `//` path or a path relative to the *calling file*; a `load("@mac//apps")`
  style module (or `load_remote` with signatures) would let one signed library serve many configs.
- First-class `pam_tid`/`sudo_local` and `defaults write` modules, both idempotent.
- `brew`-style package managers aren't needed here, but a generic `package()` interface
  could front pkg/app/binary installers.

## Not solved by signing
- **jj**: only ad-hoc signed, so there's no publisher identity to verify; we pin the tarball
  sha256, which matches the digest GitHub publishes. (starcm could accept GitHub release
  attestations: `gh attestation verify`.)
- **pam_reattach** (Touch ID sudo inside Rex): third-party, no signed binary; needs a pinned
  source build. Left conditional on the .so existing.

## 6. DONE: `install_binary`, the sibling of `install_mac_dmg` for command-line tools

(Built. Differences from this proposal: the archive file is named by `extract` (a glob, required for archives; `member` is gone) and the installed file by `install_as` (not `path`, which was ambiguous). there is no `require_signature` argument. A `signer` is
verified (macOS only) and without one a pin is required, so an unsigned tool needs no opt-out
spelling. `extract.Archive` is the exported Go API it calls, and `download.Fetcher.ParseSource` and
`Obtain` are the shared source handling the install functions use. The text below is the original
proposal.)

### The problem
Installing a CLI tool from a release tarball takes three steps and a hand-made
temp path, and the idempotence is yours to write (see `mac/jj.star`, and
`tests/integration/macos/fixtures/terraform.star`):

```python
tgz      = download(label = "fetch", url = URL, sha256 = SHA)
unpacked = extract(tgz.value, dest = temp_dir("jj"), members = ["./jj"], label = "unpack")
file(label = "install", path = home_dir(".local", "bin", "jj"), source = unpacked.value[0], mode = 0o755)
```

Nothing here is skipped when the right binary is already installed: it
re-hashes and re-copies every run, and with `signer` on `file` there is still
no way to say "skip the fetch if what's installed already passes".

### The proposal

```python
load("starcm", "install_binary")

# An ad-hoc signed tool: there is no publisher identity, so the pin is the trust anchor.
install_binary(
    "https://github.com/jj-vcs/jj/releases/download/v0.47.1/jj-v0.47.1-aarch64-apple-darwin.tar.gz",
    member = "./jj",                                  # the file inside the archive
    sha256 = "50129b52...",
    path   = "~/.local/bin/jj",
    label  = "jj",
)

# A Developer ID signed tool: the signature is verified on macOS, on the copy installed.
install_binary(
    "https://releases.hashicorp.com/terraform/1.17.0/terraform_1.17.0_darwin_arm64.zip",
    member = "terraform",
    sha256 = "7472a54c...",
    signer = "Developer ID Application: Hashicorp, Inc. (D38WU7D763)",
    path   = "/usr/local/bin/terraform",
    label  = "terraform",
)
```

- **`source`** is the first argument, as for `install_mac_dmg`: `https://`, `s3://`
  or `file:///abs/path` (http only under `--allow-insecure-http`).
- **Formats:** `.tar.gz`, `.tgz`, `.zip`, or a bare binary (no `member`). Unpacking calls the
  same Go code `extract()` runs, not a copy of it (see "Prerequisite" below). Its safety checks
  stay: no path escapes, and a tool that needs a symlink is out of scope.
- **`member`** names the file in the archive, exactly as the archive spells it.
- **Trust:** a pin (`sha256` or `signature`) is required unless `signer` is given. On macOS
  `signer` is checked on the copy that is installed, as `file(source, signer)` does today.
  (There is no opt-out argument in the built version: no signer means a pin is required.)
  `require_notarized` is optional, off by default.
- **Idempotence:** with `signer`, the call is skipped when `is_signed_by(path, signer)` is true,
  fetching nothing. With only a pin, it is skipped when the installed file's sha256 equals the
  member's, which needs the archive from the local store (a first run on a clean store fetches
  once; after that, no network).
- **Install:** write next to `path`, set `mode` (default `0o755`), then rename into place, so a
  failure leaves the previous binary.
- **Platform:** the install works on macOS, Linux and Windows. Only `signer` is macOS-only, as with
  `file(source, signer)`. A `signer` elsewhere is an error, not silently ignored.

### Prerequisite: make `extract` callable from Go, like `download.Fetcher`
`extract`'s logic isn't reusable today. The package exports only its Starlark constructor
(`New`, `WithStoreCheck`); entry validation, the `os.Root` confined writer, member filtering and
change detection are unexported and live inside `Execute` next to argument parsing. So
`install_binary` cannot call it without copying it, which we shouldn't do.

`download` already shows the pattern: `download.Fetcher` is a Go type, `download()` is a thin
wrapper, and `install_mac_dmg`, `load_remote` and `install_remote_mac_pkg` call the Fetcher. Do the
same here first, as its own change with no behavior change:

```go
// package extract
type Result struct { Paths []string; Changed bool }
func Archive(path, dest string, members []string) (Result, error)   // what extract() does
```

`extract()` becomes argument handling plus a call to `Archive`; `install_binary` calls `Archive`
too. The existing `extract` tests and docs should pass unchanged, which is the check that nothing
moved.

### A second unpacker already exists, on purpose
`libraries/macarchive` (used by `install_mac_dmg`/`install_mac_zip`) unpacks `.app` bundles with
`ditto`/`hdiutil`, because those keep the symlinks and extended attributes a code signature covers
and `extract` refuses symlinks by design. That is a different job (macOS bundles), not a rewrite
of `extract`. Its package doc should say so, so it isn't mistaken for duplication.

### Why a separate function and not `file(...)` or `extract(...)`
- `file` is the one place that installs a file, and it shouldn't learn about archives or URLs.
- `extract` has strict safety rules (no symlinks, confined writes) that stay as they are.
- `install_binary` is composition plus idempotence, the same split as `install_mac_pkg` versus
  `install_remote_mac_pkg`: the building blocks stay public, and this is the one-call form.

### Open questions
1. **Name:** `install_binary`, or `install_tool` / `install_cli`?
2. **Several files from one archive** (a tool plus its helper): a `members` list with a dict of
   destinations, or just call it twice?
3. **Windows `.exe`:** does `mode` mean anything there, and is `path` required to end in `.exe`?
4. **Version awareness:** should it record which `sha256` it installed, so a changed pin is
   noticed even if the file on disk is unchanged? Cheap, but it needs a place to keep state.
5. **GitHub attestations:** `gh attestation verify` could replace the sha256 pin for ad-hoc
   signed tools like jj. That is a different trust model and a bigger change; not part of this.

### What would change in this repo
The `extract` refactor lands first. Then `mac/jj.star` shrinks to one `install_binary` call plus
its config file, and the Terraform integration test fixture gets the same shorter form. The existing `download`, `extract` and
`file(source, signer)` flow keeps working and keeps its docs.
