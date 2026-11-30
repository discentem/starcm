load("starcm", "install_mac_dmg")

install_mac_dmg(
    "https://example.com/Agent.dmg",
    sha256 = "0" * 64,
    signer = "Developer ID Application: Example Corp (ABCDE12345)",
    require_signature = False,
    label = "Agent",
)
