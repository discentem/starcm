load("starcm", "install_mac_app", "vars")

# Install a .app that is already on disk. dest defaults to /Applications.
r = install_mac_app(
    "file://" + vars["app"],
    signer = vars["signer"],
    dest   = vars["dest"],
    label  = "Hello",
)
print("changed=%s" % r.changed)
