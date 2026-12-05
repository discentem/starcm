load("starcm", "append", "vars")

r = append(
    label  = "load snap first",
    path   = vars["managed_dir"] + "/main.conf",
    line   = "include snap.conf",
    before = "include toggles.conf",
)
print("changed=%s" % r.changed)
