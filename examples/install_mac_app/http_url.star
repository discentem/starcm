load("starcm", "install_mac_dmg")

install_mac_dmg(
    "http://example.com/Agent.dmg",
    signer = "Developer ID Application: Example Corp (ABCDE12345)",
    label  = "Agent",
)
