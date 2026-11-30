load("starcm", "install_binary", "vars")

# **/*.txt matches two files in this archive, so nothing is guessed.
install_binary(
    "http://localhost:8000/examples/extract/files/tool-1.0.tar.gz",
    extract    = "**/*.txt",
    sha256     = "bb438d86f1fc5c8d8747b30e378f5024f9ed4fd770cea6d0868075233216fb50",
    install_as = vars["bin_dir"] + "/tool",
    label      = "tool",
)
