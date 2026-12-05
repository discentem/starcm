load("starcm", "append", "vars")

append(
    label  = "missing anchor",
    path   = vars["managed_dir"] + "/main.conf",
    line   = "include other.conf",
    before = "include nothing.conf",
)
