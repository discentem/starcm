# install_mac_pkg(): real install

Installs a real signed, notarized package as root, then removes it. This
runs only in the macOS Install workflow (`.github/workflows/macos-install.yml`),
which has passwordless `sudo`. It isn't part of the regular scrut run.

The package is dockutil 3.1.3, the one the README's quick start installs: one file, `/usr/local/bin/dockutil`, no install scripts.

```scrut
$ cp -R "$TESTDIR/fixtures/." "$TMPDIR" && cd "$TMPDIR" && starcm="$(command -v starcm)" && sudo_starcm() { sudo env STARCM_REAL="${STARCM_REAL:-}" STARCM_TRANSCRIPT="${STARCM_TRANSCRIPT:-}" SCRUT_TEST="${SCRUT_TEST:-}" "$starcm" "$@"; } && test ! -e /usr/local/bin/dockutil && echo "not installed yet"
not installed yet
```

## A different signer is refused

```scrut
$ sudo_starcm --var "signer=Developer ID Installer: Example Corp (ABCDE12345)" dockutil.star 2>&1 | tail -1; test ! -e /usr/local/bin/dockutil && echo "nothing installed"
Error in install_mac_pkg: install_mac_pkg(label="install dockutil"): *dockutil-3.1.3.pkg: signed by "Developer ID Installer: Kyle Crawford (Z5J8CJBUWC)", not the expected "Developer ID Installer: Example Corp (ABCDE12345)" (glob)
nothing installed
```

## A different sha256 is refused

```scrut
$ sudo_starcm --var pkg_sha256=0000000000000000000000000000000000000000000000000000000000000000 dockutil.star 2>&1 | tail -1; test ! -e /usr/local/bin/dockutil && echo "nothing installed"
Error in install_mac_pkg: install_mac_pkg(label="install dockutil"): *dockutil-3.1.3.pkg has sha256 f60db8273fe80d7c4824588bedb538a5387675c3917edb0010dab9f52d3f2582, not the expected 0000000000000000000000000000000000000000000000000000000000000000 (glob)
nothing installed
```

## The expected signer installs it

```scrut
$ sudo_starcm dockutil.star
installed *dockutil-3.1.3.pkg, signed by "Developer ID Installer: Kyle Crawford (Z5J8CJBUWC)" | changed=True (glob)
team=Z5J8CJBUWC notarized=True
```

```scrut
$ test -x /usr/local/bin/dockutil && pkgutil --pkg-info dockutil.cli.tool | head -2
package-id: dockutil.cli.tool
version: 3.1.3
```

## Installing again does nothing

```scrut
$ sudo_starcm dockutil.star
dockutil.cli.tool 3.1.3 is already installed | changed=False
```

## Clean up

```scrut
$ sudo rm -f /usr/local/bin/dockutil && sudo pkgutil --forget dockutil.cli.tool
Forgot package 'dockutil.cli.tool' on '/'.
```
