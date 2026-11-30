# jj (Jujutsu): official GitHub release, installed to ~/.local/bin.
# The binary is only ad-hoc signed (no Developer ID), so a code signature
# can't prove origin. Trust anchor = sha256 pin, which matches the digest
# GitHub publishes for the release asset.
#   starcm mac/jj.star
load("starcm", "file", "home_dir", "install_binary", "vars")

VERSION = "0.47.1"

install_binary(
    "https://github.com/jj-vcs/jj/releases/download/v%s/jj-v%s-aarch64-apple-darwin.tar.gz" % (VERSION, VERSION),
    extract    = "**/jj",
    sha256     = "50129b527f7cd6aef82aebd4bb2b670bb56766adc509ef3279c4327aa3592255",  # aarch64-apple-darwin
    install_as = home_dir(".local", "bin", "jj"),
    label      = "jj",
)

file(
    label = "jj config",
    path = home_dir(".config", "jj", "config.toml"),
    content = """\
#:schema https://docs.jj-vcs.dev/latest/config-schema.json

[user]
name = "BK"
email = "%s"
""" % vars.get("jj_email", "2560432+discentem@users.noreply.github.com"),
    create_dirs = True,
)
