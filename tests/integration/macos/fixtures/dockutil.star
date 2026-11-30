load("starcm", "download", "install_mac_pkg", "vars")

# dockutil 3.1.3: Developer ID signed by Kyle Crawford (Z5J8CJBUWC), notarized,
# installs /usr/local/bin/dockutil.
SHA256 = "f60db8273fe80d7c4824588bedb538a5387675c3917edb0010dab9f52d3f2582"

pkg = download(
    label   = "fetch dockutil",
    url     = "https://github.com/kcrawford/dockutil/releases/download/3.1.3/dockutil-3.1.3.pkg",
    sha256  = SHA256,
)

r = install_mac_pkg(
    pkg.value,
    signer  = vars.get("signer", "Developer ID Installer: Kyle Crawford (Z5J8CJBUWC)"),
    sha256  = vars.get("pkg_sha256", SHA256),
    id      = "dockutil.cli.tool",
    version = "3.1.3",
    label   = "install dockutil",
)
print("%s | changed=%s" % (r.message, r.changed))
if r.value:
    print("team=%s notarized=%s" % (r.value.team_id, r.value.notarized))
