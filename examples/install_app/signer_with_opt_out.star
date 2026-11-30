load("starcm", "install_app")

install_app(
    "https://example.com/Agent.dmg",
    sha256 = "0" * 64,
    signer = "Developer ID Application: Example Corp (ABCDE12345)",
    require_signature = False,
    label = "Agent",
)
