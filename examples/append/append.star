load("starcm", "append", "vars")

r = append(
    label = "load my settings",
    path  = vars["managed_dir"] + "/main.conf",
    line  = "include mine.conf",
)
print("changed=%s: %s" % (r.changed, r.message))
