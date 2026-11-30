load("starcm", "install_binary", "vars")

install_binary(
    "http://localhost:8000/examples/extract/files/tool-1.0.tar.gz",
    extract    = "*/tool",
    install_as = vars["bin_dir"] + "/tool",
    label      = "tool",
)
