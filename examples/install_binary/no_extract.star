load("starcm", "install_binary", "vars")

# An archive with no extract: which file in it is the tool?
install_binary(
    "http://localhost:8000/examples/extract/files/tool-1.0.tar.gz",
    sha256     = "bb438d86f1fc5c8d8747b30e378f5024f9ed4fd770cea6d0868075233216fb50",
    install_as = vars["bin_dir"] + "/tool",
    label      = "tool",
)
