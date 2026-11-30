load("starcm", "install_app", "platform", "vars")

# Drives install_app() from --var flags so install_app.md can try each case.
p = platform()
if (p.os, p.arch) != ("darwin", "arm64"):
    fail("this test needs an Apple silicon Mac, not %s/%s" % (p.os, p.arch))

args = {"dest": vars["dest"]}
for name in ["signer", "sha256"]:
    if vars.get(name, ""):
        args[name] = vars[name]
if vars.get("require_signature", "") == "false":
    args["require_signature"] = False
if vars.get("require_notarized", "") == "true":
    args["require_notarized"] = True

r = install_app(vars["url"], label = vars["label"], **args)
print("changed=%s %s" % (r.changed, r.message))
