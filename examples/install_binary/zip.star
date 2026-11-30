load("starcm", "install_binary", "vars")

install_binary(
    "http://localhost:8000/examples/extract/files/tool-1.0.zip",
    extract    = "tool-1.0/tool",
    sha256     = "da3bf2e6a81a33c97858840bdfc119be2c127638e62595e18130af760d51a7f9",
    install_as = vars["bin_dir"] + "/zip-tool",
    mode       = 0o700,
    label      = "zip tool",
)
