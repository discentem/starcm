# install_app: install real signed apps from their vendors

Installs Secretive 4.0.0 (a small zip) and Ghostty 1.4.0 (a disk image) into
a scratch directory with `install_app`, so nothing in `/Applications` is
touched. This runs only in the macOS Install workflow
(`.github/workflows/macos-install.yml`): it downloads from GitHub and
ghostty.org, needs an Apple silicon Mac, and needs network access for the
notarization check. It isn't part of the regular scrut run.

```scrut
$ cp -R "$TESTDIR/fixtures/." "$TMPDIR" && cd "$TMPDIR" && export TMP="$TMPDIR" TEMP="$TMPDIR" && store="$TMPDIR/store" && apps="$TMPDIR/apps" && mkdir "$apps" && secretive_url=https://github.com/maxgoedjen/secretive/releases/download/v4.0.0/Secretive.zip && secretive_sha=877517e212938ffb7048bc7b6811e992194ba4b3eaa4dae36405b6303d1ac1fa && secretive_signer="Developer ID Application: Max Goedjen (Z72PRUAWF6)" && echo ready
ready
```

## The signer is required

Leaving `signer` out isn't an opt-out.

```scrut
$ starcm --store-dir "$store" --var dest="$apps" --var url="$secretive_url" --var sha256="$secretive_sha" --var label=Secretive install_app.star 2>&1 | grep '^Error'; ls -A "$apps"
Error in install_app: install_app(label="Secretive"): signer must name the certificate with its Team ID, * (glob)
```

## Opting out of the signature still needs a pin

```scrut
$ starcm --store-dir "$store" --var dest="$apps" --var url="$secretive_url" --var require_signature=false --var label=Secretive install_app.star 2>&1 | grep '^Error'; ls -A "$apps"
Error in install_app: install_app(label="Secretive"): with require_signature = False, pass sha256 or signature so something is verified
```

## A different signer is refused and nothing is installed

```scrut
$ starcm --store-dir "$store" --var dest="$apps" --var url="$secretive_url" --var sha256="$secretive_sha" --var "signer=Developer ID Application: Example Corp (ABCDE12345)" --var label=Secretive install_app.star 2>&1 | grep '^Error'; ls -A "$apps"
Error in install_app: install_app(label="Secretive"): *Secretive.zip: signed by "Developer ID Application: Max Goedjen (Z72PRUAWF6)", not the expected "Developer ID Application: Example Corp (ABCDE12345)" (glob)
```

## A wrong sha256 is refused and nothing is installed

```scrut
$ starcm --store-dir "$store" --var dest="$apps" --var url="$secretive_url" --var sha256=0000000000000000000000000000000000000000000000000000000000000000 --var "signer=$secretive_signer" --var label=Secretive install_app.star 2>&1 | grep -c '^Error'; ls -A "$apps"
1
```

## The vendor's signature installs it

```scrut
$ starcm --store-dir "$store" --var dest="$apps" --var url="$secretive_url" --var sha256="$secretive_sha" --var "signer=$secretive_signer" --var label=Secretive install_app.star
changed=True installed */Secretive.app, signed by "Developer ID Application: Max Goedjen (Z72PRUAWF6)" (notarized: true; was: not installed) (glob)
```

```scrut
$ codesign --verify --strict --deep --check-notarization "$apps/Secretive.app" && echo valid; ls -A "$apps"
valid
Secretive.app
```

## Running it again changes nothing

```scrut
$ starcm --store-dir "$store" --var dest="$apps" --var url="$secretive_url" --var sha256="$secretive_sha" --var "signer=$secretive_signer" --var label=Secretive install_app.star
changed=False */Secretive.app is already installed, signed by "Developer ID Application: Max Goedjen (Z72PRUAWF6)" (notarized: true) (glob)
```

## A modified app is replaced

```scrut
$ echo junk >> "$apps/Secretive.app/Contents/Resources/junk.txt" && starcm --store-dir "$store" --var dest="$apps" --var url="$secretive_url" --var sha256="$secretive_sha" --var "signer=$secretive_signer" --var label=Secretive install_app.star | grep -c "a sealed resource is missing or invalid"
1
```

```scrut
$ test ! -e "$apps/Secretive.app/Contents/Resources/junk.txt" && ls -A "$apps"
Secretive.app
```

## An app signed by someone else is replaced by the right one

An app that exists but fails the signer check counts as not installed. Here
the checked signer is deliberately wrong for what's there, and the fetched
copy is refused too, so the existing app survives untouched.

```scrut
$ starcm --store-dir "$store" --var dest="$apps" --var url="$secretive_url" --var sha256="$secretive_sha" --var "signer=Developer ID Application: Example Corp (ABCDE12345)" --var label=Secretive install_app.star 2>&1 | grep -c '^Error'; codesign --verify --strict --deep "$apps/Secretive.app" && echo still-valid
1
still-valid
```

## A floating "latest" URL is trusted only through its signature

No `sha256`: the download is fetched over https and the code signature is the
only pin.

```scrut
$ rm -rf "$apps/Secretive.app" && starcm --store-dir "$store" --var dest="$apps" --var url=https://github.com/maxgoedjen/secretive/releases/latest/download/Secretive.zip --var "signer=$secretive_signer" --var label=Secretive install_app.star | sed -E "s#/[^ ]*/apps/#APPS/#"
changed=True installed APPS/Secretive.app, signed by "Developer ID Application: Max Goedjen (Z72PRUAWF6)" (notarized: true; was: not installed)
```

## A disk image installs too

```scrut
$ starcm --store-dir "$store" --var dest="$apps" --var url=https://release.files.ghostty.org/1.4.0/Ghostty.dmg --var sha256=3a02075dbd24318d778426af41dee5507d53ecc4578ede96912ec9ce6d18d3e8 --var "signer=Developer ID Application: Mitchell Hashimoto (24VZTF6M5V)" --var require_notarized=true --var label=Ghostty install_app.star
changed=True installed */Ghostty.app, signed by "Developer ID Application: Mitchell Hashimoto (24VZTF6M5V)" (notarized: true; was: not installed) (glob)
```

```scrut
$ codesign --verify --strict --deep "$apps/Ghostty.app" && echo valid; hdiutil info | grep -c "$TMPDIR" || true
valid
0
```

## Opting out of the signature installs by sha256 alone

```scrut
$ rm -rf "$apps/Secretive.app" && starcm --store-dir "$store" --var dest="$apps" --var url="$secretive_url" --var sha256="$secretive_sha" --var require_signature=false --var label=Secretive install_app.star | sed -E "s#/[^ ]*/apps/#APPS/#"
changed=True installed APPS/Secretive.app (signature not verified; was: not installed)
```

```scrut
$ starcm --store-dir "$store" --var dest="$apps" --var url="$secretive_url" --var sha256="$secretive_sha" --var require_signature=false --var label=Secretive install_app.star
changed=False */Secretive.app is already installed (signature not verified) (glob)
```
