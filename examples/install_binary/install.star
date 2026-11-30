load("starcm", "install_binary", "vars")

# tool-1.0.tar.gz is served by the test server; sha256 is what authenticates it.
# Name the file inside the archive with member, and where to put it with path.
r = install_binary(
    "http://localhost:8000/examples/extract/files/tool-1.0.tar.gz",
    member = "tool-1.0/tool",
    sha256 = "bb438d86f1fc5c8d8747b30e378f5024f9ed4fd770cea6d0868075233216fb50",
    path   = vars["bin_dir"] + "/tool",
    label  = "tool",
)
print("changed=%s" % r.changed)
