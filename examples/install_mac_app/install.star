load("starcm", "install_mac_dmg")

# Ghostty 1.4.0 from its vendor. sha256 pins this exact build; signer says who
# must have signed the app inside it. Both must hold.
r = install_mac_dmg(
    "https://release.files.ghostty.org/1.4.0/Ghostty.dmg",
    sha256 = "3a02075dbd24318d778426af41dee5507d53ecc4578ede96912ec9ce6d18d3e8",
    signer = "Developer ID Application: Mitchell Hashimoto (24VZTF6M5V)",
    label  = "Ghostty",
)
print("changed=%s" % r.changed)
