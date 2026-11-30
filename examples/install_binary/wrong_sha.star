load("starcm", "install_binary", "vars")

install_binary(
    "http://localhost:8000/examples/extract/files/tool-1.0.tar.gz",
    member = "tool-1.0/tool",
    sha256 = "0000000000000000000000000000000000000000000000000000000000000000",
    path   = vars["bin_dir"] + "/tool",
    label  = "tool",
)
