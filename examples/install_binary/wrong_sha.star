load("starcm", "install_binary", "vars")

install_binary(
    "http://localhost:8000/examples/extract/files/tool-1.0.tar.gz",
    extract    = "*/tool",
    sha256     = "0000000000000000000000000000000000000000000000000000000000000000",
    install_as = vars["bin_dir"] + "/tool",
    label      = "tool",
)
