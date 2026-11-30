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
