load("starcm", "install_binary", "vars")

# A file:// source is read from this machine and never fetched. Here it is the
# archive already on disk, pinned the same way. The URL needs three slashes
# (file:///C:/x on Windows), so a path that doesn't start with / gets one.
path = vars["archive"]
install_binary(
    "file://" + path if path.startswith("/") else "file:///" + path,
    extract    = "*/tool",
    sha256     = "bb438d86f1fc5c8d8747b30e378f5024f9ed4fd770cea6d0868075233216fb50",
    install_as = vars["bin_dir"] + "/from-file",
    label      = "from file",
)
