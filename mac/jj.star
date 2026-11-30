# jj (Jujutsu): official GitHub release, installed to ~/.local/bin.
# The binary is only ad-hoc signed (no Developer ID), so a code signature
# can't prove origin. Trust anchor = sha256 pin, which matches the digest
# GitHub publishes for the release asset.
#   starcm mac/jj.star
load("starcm", "download", "extract", "file", "vars", "home_dir")

VERSION = "0.47.1"
SHA256  = "50129b527f7cd6aef82aebd4bb2b670bb56766adc509ef3279c4327aa3592255"  # aarch64-apple-darwin

tgz = download(
    label  = "jj %s" % VERSION,
    url    = "https://github.com/jj-vcs/jj/releases/download/v%s/jj-v%s-aarch64-apple-darwin.tar.gz" % (VERSION, VERSION),
    sha256 = SHA256,
)
unpacked = extract(label = "unpack jj", archive = tgz.value, dest = home_dir(".cache", "starcm", "jj-" + VERSION), members = ["./jj"])
file(
    label  = "install jj",
    path   = home_dir(".local", "bin", "jj"),
    source = unpacked.value[0],
    mode   = 0o755,
    create_dirs = True,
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
