# append

[← All functions](../README.md)

Use `append` to make sure a file has a line, such as one that includes your own
settings from a file something else owns. The rest of the file is left as it
is, and nothing is written when the line is already there.

## Syntax

```python
load("starcm", "append")

append(
    label  = "load my settings",                         # required
    path   = "~/.config/hypr/hyprland.lua",              # required
    line   = 'require("hypr.mine")',                     # required
    before = 'require("default.hypr.toggles")',          # default: add at the end
)
```

## Arguments

| Argument | Type | Default | Description |
| --- | --- | --- | --- |
| `path` | string | required | The file to change, positionally or as `path =`. An absolute path; a leading `~` expands to the home directory. It must already exist: use [file](file.md) to create one. |
| `line` | string | required | The line to have, positionally or as `line =`, without a newline. |
| `before` | string | none | Add `line` above the first line that is exactly this. It's plain text, not a pattern. If no line matches, the run fails. |

"Already there" means a whole line is exactly `line`, wherever it is in the
file; indentation counts. A line found elsewhere isn't moved to sit above
`before`.

`append` also takes the [common arguments](../common-functionality.md#common-arguments): `label`
(required), `only_if`, `not_if`, `timeout` and
`what_if`. `what_if = True` reports whether the line would be added, and
writes nothing.

## Returns

A [starcm_result](../common-functionality.md#starcm_result):

| Field | Value |
| --- | --- |
| `success` | `True` |
| `changed` | `True` when the line was (or, with `what_if`, would be) added |
| `message` | One of `added the line to "<path>"`, `would add the line to "<path>"` or `file "<path>" already has the line` |
| `value` | `None` |

## Examples

Each example runs in a scratch copy of
[examples/append/](../../examples/append).

```scrut
$ cp -R "$TESTDIR/../../examples/append/." "$TMPDIR" && cd "$TMPDIR" && managed="$(pwd -W 2>/dev/null || pwd)"
```

### Add a line

```python
# examples/append/append.star
load("starcm", "append", "vars")

r = append(
    label = "load my settings",
    path  = vars["managed_dir"] + "/main.conf",
    line  = "include mine.conf",
)
print("changed=%s: %s" % (r.changed, r.message))
```

```scrut
$ starcm --var managed_dir="$managed" append.star > first.txt && cat main.conf
include toggles.conf
include mine.conf
```

A second run changes nothing:

```scrut
$ starcm --var managed_dir="$managed" append.star > second.txt && grep -c "changed=False" second.txt
1
```

### Add a line above another

```python
# examples/append/before.star
load("starcm", "append", "vars")

r = append(
    label  = "load snap first",
    path   = vars["managed_dir"] + "/main.conf",
    line   = "include snap.conf",
    before = "include toggles.conf",
)
print("changed=%s" % r.changed)
```

```scrut
$ starcm --var managed_dir="$managed" before.star && cat main.conf
changed=True
include snap.conf
include toggles.conf
include mine.conf
```

## Errors and edge cases

The run stops when the `before` line isn't in the file, and the file isn't
changed:

```scrut
$ starcm --var managed_dir="$managed" edge/no_anchor.star > error.txt 2>&1 || grep -c "to add it before" error.txt
1
```

```scrut
$ cat main.conf
include snap.conf
include toggles.conf
include mine.conf
```
