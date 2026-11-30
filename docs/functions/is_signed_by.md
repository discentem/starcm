# is_signed_by

[← All functions](../README.md)

`is_signed_by` is a query that answers one question: is the app or binary at
`path` there, and does it pass every check
[check_mac_signature](check_mac_signature.md) makes for `signer`? It returns
`True` or `False`, and never stops the run over a failed check. That makes it
the right thing to put in `not_if` so a step is skipped once an app is
installed:

```python
download(..., not_if = is_signed_by("/Applications/Ghostty.app", signer))
```

A missing file, unsigned or modified code, another signer, and (with
`require_notarized = True`) an app Apple hasn't notarized are all `False`.
Notarization is not required by default.

[install_mac_app, install_mac_dmg and install_mac_zip](install_mac_app.md)
already skip themselves when the installed app passes the same check, so you
only need `is_signed_by` when composing the steps yourself.

## Syntax

```python
load("starcm", "is_signed_by")

is_signed_by(
    "/Applications/Ghostty.app",                                              # path, required
    "Developer ID Application: Mitchell Hashimoto (24VZTF6M5V)",              # signer, required
    require_notarized = False,
)
```

It only works on macOS; elsewhere it stops the run.

## Examples

These run in a scratch copy of
[examples/install_mac_app/](../../examples/install_mac_app).

```scrut
$ cp -R "$TESTDIR/../../examples/install_mac_app/." "$TMPDIR" && cd "$TMPDIR"
```

An app that isn't installed isn't signed by anyone, so the answer is `False`,
not an error:

```python
# examples/install_mac_app/is_signed_by.star
load("starcm", "is_signed_by")

SIGNER = "Developer ID Application: Mitchell Hashimoto (24VZTF6M5V)"

# Nothing is installed at this path, so nothing there is signed by anyone.
print(is_signed_by("/Applications/NoSuchApp.app", SIGNER))
```

```scrut
$ starcm is_signed_by.star 2>&1 | grep -E '^(False|Error)'
(False|Error in is_signed_by: is_signed_by: is_signed_by\(\) only works on macOS) (regex)
```
