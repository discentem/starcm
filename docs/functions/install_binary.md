# install_binary

[← All functions](../README.md)

Use `install_binary` to install a command-line tool from a release archive, or
a bare file, as a file at `install_as`. It is [download](download.md),
[extract](extract.md) and [file](file.md) in one call, and it works on every
OS. It does the same checks those do, and adds idempotence: an installed tool
that is already right is left alone.

## Syntax

```python
load("starcm", "install_binary")

install_binary(
    "https://github.com/jj-vcs/jj/releases/download/v0.47.1/jj-v0.47.1-aarch64-apple-darwin.tar.gz",  # source, required
    extract    = "**/jj",          # an archive: the file in it to take (a name or a glob)
    sha256     = "50129b52...",    # a pin: sha256, or signature = "...sig"
    signer     = "Developer ID Application: Example Corp (ABCDE12345)",  # macOS: or this instead of a pin
    install_as = "~/.local/bin/jj",# required: the installed file
    mode       = 0o755,            # default
    label      = "jj",
)

# A bare file needs no extract, and nothing is unpacked:
install_binary("https://example.com/releases/mytool", sha256 = "...", install_as = "~/.local/bin/mytool", label = "mytool")
```

## Arguments

| Argument | Type | Default | Description |
| --- | --- | --- | --- |
| `source` | string | required | Where it comes from: `https://`, `s3://`, or `file:///absolute/path`. `http://` only under [--allow-insecure-http](../cli.md#--allow-insecure-http). |
| `install_as` | string | required | The installed file, as a full path (`~` expands). This is a file, not a directory. Parent directories are created. |
| `extract` | string | see below | For a `.zip`, `.tar.gz` or `.tgz`: the file in the archive to install, as a name or a glob. |
| `sha256` | string | see below | Pin the download to one build. |
| `signature` | string | see below | Pin it by a [starcm signature](../cli.md#--trusted-keys-dir) instead. Not for `file://` sources. |
| `signer` | string | see below | macOS only: the `Developer ID Application: Name (TEAMID)` that must have signed the tool. |
| `require_notarized` | bool | `False` | With `signer`: also require Apple's notarization. |
| `mode` | int | `0o755` | The installed file's permissions (not compared on Windows). |

`install_binary` also takes the [common arguments](../common-functionality.md#common-arguments).

## Archives and `extract`

A release archive usually holds more than the tool: a license, a readme,
maybe a folder named for the version. `extract` says which file to take, and
it is required for a `.zip`, `.tar.gz` or `.tgz` source. A bare file takes no
`extract`, and giving one is an error. Nothing is guessed.

`extract` is a glob matched against the names of the files in the archive,
with `/` between folders:

| Pattern | Matches |
| --- | --- |
| `tool-1.0/tool` | exactly that file |
| `*/tool` | `tool` in any one folder, whatever it is named |
| `**/tool` | `tool` at any depth, including the top |
| `tool-*/bin/tool` | `*`, `?` and `[a-z]` work within a name |

A name is matched with any leading `./` removed, so `jj` matches an entry
the archive spells `./jj`. The pattern must match exactly one file: none, or
several, is an error that names what it found. The unpacking is done by the
same code as [extract](extract.md), with the same safety checks (no path
escapes, no symbolic links).

## Trusting what is installed

Something must authenticate the download, so one of these is required:

- **A pin** (`sha256` or `signature`): the download must match it. This works everywhere
  and is the only option for a tool with no Developer ID, such as an ad-hoc signed one.
- **`signer`** (macOS only): the tool's code signature must chain to Apple and name that
  developer. It is checked on the copy that is installed, so the file can't change between
  the check and the install. With `signer` a pin is optional; give both for the strictest
  install. On Linux and Windows a `signer` is an error rather than silently ignored.

Leaving out both is an error.

## How it works

1. With `signer`: if the file at `install_as` already passes, stop. Nothing is fetched.
2. Get the source with the same machinery as [download](download.md): the shared
   HTTP client and the [local store](download.md#the-local-store). A `file://` source is
   copied.
3. For an archive, unpack the one file `extract` selects.
4. With only a pin: if `install_as` already holds the same bytes and permissions, stop.
5. Verify the unpacked file (with `signer`), copy it next to `install_as`, verify the copy,
   then rename it into place. A failure leaves the previous file.

`what_if` reports what would be installed without changing anything.

## Returns

A [starcm_result](../common-functionality.md#starcm_result). With `signer`, `value` is the
`mac_signature` struct [check_mac_signature](check_mac_signature.md) returns. `message` says
why it installed (`was: not installed`, `was: contents differ from the download`, or the
signature failure).

## Examples

These download from the test server on port 8000 (CI starts one with
`python3 -m http.server 8000 --bind 127.0.0.1`), so they need
[--allow-insecure-http](../cli.md#--allow-insecure-http), and they use a scratch store.
Checking a `signer` needs a real signed tool on a Mac, so that case is in
[tests/integration/macos/install_binary.md](../../tests/integration/macos/install_binary.md).
They run in a scratch copy of [examples/install_binary/](../../examples/install_binary).

```scrut
$ cp -R "$TESTDIR/../../examples/install_binary/." "$TMPDIR" && cd "$TMPDIR" && managed="$(pwd -W 2>/dev/null || pwd)"
```

```scrut
$ store="$TMPDIR/store"; case "$(uname -s)" in MINGW*|MSYS*|CYGWIN*) store_root=$(mktemp -d "$(cygpath -u "$LOCALAPPDATA")/starcm-docs.XXXXXX") && store="$store_root/store" ;; esac
```

### Install a tool from an archive

```python
# examples/install_binary/install.star
load("starcm", "install_binary", "vars")

# tool-1.0.tar.gz is served by the test server; sha256 is what authenticates it.
# It is an archive, so extract says which file in it to take: a name or a glob.
# The folder's name changes with each release, so a glob is steadier than
# "tool-1.0/tool".
r = install_binary(
    "http://localhost:8000/examples/extract/files/tool-1.0.tar.gz",
    extract    = "*/tool",
    sha256     = "bb438d86f1fc5c8d8747b30e378f5024f9ed4fd770cea6d0868075233216fb50",
    install_as = vars["bin_dir"] + "/tool",
    label      = "tool",
)
print("changed=%s" % r.changed)
```

```scrut
$ starcm --allow-insecure-http --store-dir "$store" --var bin_dir="$managed/bin" install.star && tail -1 bin/tool
changed=True
echo tool 1.0
```

### Running it again changes nothing

```scrut
$ starcm --allow-insecure-http --store-dir "$store" --var bin_dir="$managed/bin" install.star
changed=False
```

### A modified tool is replaced

```scrut
$ echo tampered > bin/tool && starcm --allow-insecure-http --store-dir "$store" --var bin_dir="$managed/bin" install.star && tail -1 bin/tool
changed=True
echo tool 1.0
```

### A zip works the same way, and `mode` sets the permissions

```python
# examples/install_binary/zip.star
load("starcm", "install_binary", "vars")

install_binary(
    "http://localhost:8000/examples/extract/files/tool-1.0.zip",
    extract    = "tool-1.0/tool",
    sha256     = "da3bf2e6a81a33c97858840bdfc119be2c127638e62595e18130af760d51a7f9",
    install_as = vars["bin_dir"] + "/zip-tool",
    mode       = 0o700,
    label      = "zip tool",
)
```

```scrut
$ starcm --allow-insecure-http --store-dir "$store" --var bin_dir="$managed/bin" zip.star && tail -1 bin/zip-tool
echo tool 1.0
```

### Install from a file on disk

```python
# examples/install_binary/from_file.star
load("starcm", "install_binary", "vars")

# A file:// source is read from this machine and never fetched. Here it is the
# archive already on disk, pinned the same way. The URL needs three slashes
# (file:///C:/x on Windows), so a path that doesn't start with / gets one.
path = vars["archive"]
install_binary(
    "file://" + path if path.startswith("/") else "file:///" + path,
    extract    = "*/tool",
    sha256     = "bb438d86f1fc5c8d8747b30e378f5024f9ed4fd770cea6d0868075233216fb50",
    install_as = vars["bin_dir"] + "/from-file",
    label      = "from file",
)
```

```scrut
$ archive="$(cd "$TESTDIR/../../examples/extract/files" && (pwd -W 2>/dev/null || pwd))/tool-1.0.tar.gz"; starcm --var archive="$archive" --var bin_dir="$managed/bin" from_file.star && tail -1 bin/from-file
echo tool 1.0
```

### A pin or a signer is required

```python
# examples/install_binary/no_pin.star
load("starcm", "install_binary", "vars")

install_binary(
    "http://localhost:8000/examples/extract/files/tool-1.0.tar.gz",
    extract    = "*/tool",
    install_as = vars["bin_dir"] + "/tool",
    label      = "tool",
)
```

```scrut
$ starcm --allow-insecure-http --store-dir "$store" --var bin_dir="$managed/none" no_pin.star 2>&1
Traceback (most recent call last):
  no_pin.star:3:15: in <toplevel>
Error in install_binary: install_binary(label="tool"): pass sha256 or signature to pin the download, or signer (macOS) to check its code signature
[1]
```

### A wrong sha256 installs nothing

```python
# examples/install_binary/wrong_sha.star
load("starcm", "install_binary", "vars")

install_binary(
    "http://localhost:8000/examples/extract/files/tool-1.0.tar.gz",
    extract    = "*/tool",
    sha256     = "0000000000000000000000000000000000000000000000000000000000000000",
    install_as = vars["bin_dir"] + "/tool",
    label      = "tool",
)
```

```scrut
$ starcm --allow-insecure-http --store-dir "$store" --var bin_dir="$managed/none" wrong_sha.star 2>&1 | grep '^Error'; ls none 2>/dev/null | wc -l | tr -d ' '
Error in install_binary: expected sha256 hash 0000000000000000000000000000000000000000000000000000000000000000, got bb438d86f1fc5c8d8747b30e378f5024f9ed4fd770cea6d0868075233216fb50
0
```

### An archive needs extract

```python
# examples/install_binary/no_extract.star
load("starcm", "install_binary", "vars")

# An archive with no extract: which file in it is the tool?
install_binary(
    "http://localhost:8000/examples/extract/files/tool-1.0.tar.gz",
    sha256     = "bb438d86f1fc5c8d8747b30e378f5024f9ed4fd770cea6d0868075233216fb50",
    install_as = vars["bin_dir"] + "/tool",
    label      = "tool",
)
```

```scrut
$ starcm --allow-insecure-http --store-dir "$store" --var bin_dir="$managed/none" no_extract.star 2>&1 | grep '^Error'
Error in install_binary: install_binary(label="tool"): tool-1.0.tar.gz is an archive: say which file to extract with extract = "...", a name or glob such as "**/tool"
```

### A bare file takes no extract

```python
# examples/install_binary/extract_on_bare.star
load("starcm", "install_binary", "vars")

# Makefile isn't an archive, so there is nothing to extract from.
install_binary(
    "http://localhost:8000/Makefile",
    extract    = "tool",
    sha256     = "0000000000000000000000000000000000000000000000000000000000000000",
    install_as = vars["bin_dir"] + "/tool",
    label      = "tool",
)
```

```scrut
$ starcm --allow-insecure-http --store-dir "$store" --var bin_dir="$managed/none" extract_on_bare.star 2>&1 | grep '^Error'
Error in install_binary: install_binary(label="tool"): extract is for archives (.zip, .tar.gz, .tgz); Makefile isn't one
```

### extract must match a file

```python
# examples/install_binary/no_match.star
load("starcm", "install_binary", "vars")

install_binary(
    "http://localhost:8000/examples/extract/files/tool-1.0.tar.gz",
    extract    = "*/nope",
    sha256     = "bb438d86f1fc5c8d8747b30e378f5024f9ed4fd770cea6d0868075233216fb50",
    install_as = vars["bin_dir"] + "/tool",
    label      = "tool",
)
```

```scrut
$ starcm --allow-insecure-http --store-dir "$store" --var bin_dir="$managed/none" no_match.star 2>&1 | grep '^Error'
Error in install_binary: install_binary\(label="tool"\): no file in .*tool-1\.0\.tar\.gz matches "\*/nope" (regex)
```

### extract must match only one file

Several matches is an error that lists them, so the wrong file is never
installed.

```python
# examples/install_binary/several_matches.star
load("starcm", "install_binary", "vars")

# **/*.txt matches two files in this archive, so nothing is guessed.
install_binary(
    "http://localhost:8000/examples/extract/files/tool-1.0.tar.gz",
    extract    = "**/*.txt",
    sha256     = "bb438d86f1fc5c8d8747b30e378f5024f9ed4fd770cea6d0868075233216fb50",
    install_as = vars["bin_dir"] + "/tool",
    label      = "tool",
)
```

```scrut
$ starcm --allow-insecure-http --store-dir "$store" --var bin_dir="$managed/none" several_matches.star 2>&1 | grep '^Error'
Error in install_binary: install_binary\(label="tool"\): "\*\*/\*\.txt" matches 2 files in .*tool-1\.0\.tar\.gz: tool-1\.0/README\.txt, tool-1\.0/docs/LICENSE\.txt (regex)
```

### A signer needs its Team ID

```python
# examples/install_binary/bad_signer.star
load("starcm", "install_binary", "vars")

install_binary(
    "http://localhost:8000/examples/extract/files/tool-1.0.tar.gz",
    extract    = "*/tool",
    signer     = "Acme",
    install_as = vars["bin_dir"] + "/tool",
    label      = "tool",
)
```

```scrut
$ starcm --allow-insecure-http --store-dir "$store" --var bin_dir="$managed/none" bad_signer.star 2>&1 | grep '^Error'
Error in install_binary: install_binary(label="tool"): signer must name the certificate with its Team ID, e.g. "Developer ID Application: Example Corp (ABCDE12345)", not "Acme"
```

```scrut
$ rm -rf "$store" ${store_root:+"$store_root"}
```
