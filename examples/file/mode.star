load("starcm", "file", "vars")

r = file(
    label   = "run script",
    path    = vars["managed_dir"] + "/run.sh",
    content = "#!/bin/sh\n",
    mode    = 0o755,
)
print("changed=%s" % r.changed)
