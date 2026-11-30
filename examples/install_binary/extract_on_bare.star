load("starcm", "install_binary", "vars")

# Makefile isn't an archive, so there is nothing to extract from.
install_binary(
    "http://localhost:8000/Makefile",
    extract    = "tool",
    sha256     = "0000000000000000000000000000000000000000000000000000000000000000",
    install_as = vars["bin_dir"] + "/tool",
    label      = "tool",
)
