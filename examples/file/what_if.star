load("starcm", "file", "vars")

r = file(
    label   = "preview settings",
    path    = vars["managed_dir"] + "/preview.conf",
    content = "server = https://config.example.com\nchannel = beta\n",
    what_if = True,
)
print("changed=%s" % r.changed)
