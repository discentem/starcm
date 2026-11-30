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
