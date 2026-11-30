load("starcm", "install_binary", "vars")

# tool-1.0.tar.gz is served by the test server; sha256 is what authenticates it.
# It is an archive, so extract says which file in it to take: a name or a glob.
# The folder's name changes with each release, so a glob is steadier than
# "tool-1.0/tool".
r = install_binary(
    "http://localhost:8000/examples/extract/files/tool-1.0.tar.gz",
    extract    = "*/tool",
    sha256     = "bb438d86f1fc5c8d8747b30e378f5024f9ed4fd770cea6d0868075233216fb50",
    install_as = vars["bin_dir"] + "/tool",
    label      = "tool",
)
print("changed=%s" % r.changed)
