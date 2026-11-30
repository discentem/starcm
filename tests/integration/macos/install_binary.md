# install_binary: install a real signed tool from its vendor

Installs the real Terraform 1.17.0 CLI for Apple silicon into a scratch
directory with `install_binary`, checking HashiCorp's Developer ID signature
on the copy it installs. This runs only in the macOS Install workflow
(`.github/workflows/macos-install.yml`), because it downloads 36 MB from
releases.hashicorp.com and needs an Apple silicon Mac and network access for
the notarization check. It isn't part of the regular scrut run.

```scrut
$ cp -R "$TESTDIR/fixtures/." "$TMPDIR" && cd "$TMPDIR" && export TMP="$TMPDIR" TEMP="$TMPDIR" && store="$TMPDIR/store" && bin="$TMPDIR/bin" && sha=7472a54cca911d46c0e399a5ebbce44444912d0d4dad7495f37f1fa51e7ca6b7 && signer="Developer ID Application: Hashicorp, Inc. (D38WU7D763)" && echo ready
ready
```

## A different signer is refused, and nothing is installed

```scrut
$ starcm --store-dir "$store" --var bin_dir="$bin" --var sha256="$sha" --var "signer=Developer ID Application: Example Corp (ABCDE12345)" install_binary.star 2>&1 | grep '^Error'; ls -A "$bin" 2>/dev/null | wc -l | tr -d ' '
Error in install_binary: install_binary(label="terraform"): *: signed by "Developer ID Application: Hashicorp, Inc. (D38WU7D763)", not the expected "Developer ID Application: Example Corp (ABCDE12345)" (glob)
0
```

## HashiCorp's signature installs it

```scrut
$ starcm --store-dir "$store" --var bin_dir="$bin" --var sha256="$sha" --var "signer=$signer" --var require_notarized=true install_binary.star | sed -E 's#installed .*/terraform,#installed TERRAFORM,#'
changed=True installed TERRAFORM, signed by "Developer ID Application: Hashicorp, Inc. (D38WU7D763)" (notarized: true; was: not installed)
```

```scrut
$ "$bin/terraform" version | head -1; stat -f %Lp "$bin/terraform"; ls -A "$bin"
Terraform v1.17.0
755
terraform
```

## A signed tool that is already installed is not fetched again

With a `signer`, an installed tool that passes is final, so this run makes no
request at all: it works with the network unreachable.

```scrut
$ HTTPS_PROXY=http://127.0.0.1:9 starcm --store-dir "$TMPDIR/empty-store" --var bin_dir="$bin" --var "signer=$signer" install_binary.star | sed -E 's#installed .*/terraform is#installed TERRAFORM is#'
changed=False */terraform is already installed, signed by "Developer ID Application: Hashicorp, Inc. (D38WU7D763)" (glob)
```

## A modified tool is replaced

```scrut
$ printf junk >> "$bin/terraform" && starcm --store-dir "$store" --var bin_dir="$bin" --var sha256="$sha" --var "signer=$signer" install_binary.star | grep -c "changed=True"; "$bin/terraform" version | head -1
1
Terraform v1.17.0
```

## Without a signer the pin alone authenticates it

```scrut
$ rm "$bin/terraform" && starcm --store-dir "$store" --var bin_dir="$bin" --var sha256="$sha" install_binary.star | cut -c1-12; starcm --store-dir "$store" --var bin_dir="$bin" --var sha256="$sha" install_binary.star | cut -c1-13
changed=True
changed=False
```
