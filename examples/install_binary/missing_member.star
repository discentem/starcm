load("starcm", "install_binary", "vars")

install_binary(
    "http://localhost:8000/examples/extract/files/tool-1.0.tar.gz",
    member = "tool-1.0/nope",
    sha256 = "bb438d86f1fc5c8d8747b30e378f5024f9ed4fd770cea6d0868075233216fb50",
    path   = vars["bin_dir"] + "/tool",
    label  = "tool",
)
