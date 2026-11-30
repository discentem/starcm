load("starcm", "install_binary", "vars")

install_binary(
    "http://localhost:8000/examples/extract/files/tool-1.0.tar.gz",
    member = "tool-1.0/tool",
    path   = vars["bin_dir"] + "/tool",
    label  = "tool",
)
