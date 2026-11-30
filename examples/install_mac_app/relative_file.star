load("starcm", "install_mac_app")

install_mac_app(
    "file://Downloads/Hello.app",
    signer = "Developer ID Application: Example Corp (ABCDE12345)",
    label  = "Hello",
)
