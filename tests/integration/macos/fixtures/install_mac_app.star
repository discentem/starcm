load("starcm", "install_mac_app", "install_mac_dmg", "install_mac_zip", "platform", "vars")

# Drives install_mac_dmg(), install_mac_zip() or install_mac_app() (--var fn=dmg|zip|app) from --var flags so install_mac_app.md can try each case.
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

fns = {"dmg": install_mac_dmg, "zip": install_mac_zip, "app": install_mac_app}
r = fns[vars.get("fn", "zip")](vars["url"], label = vars["label"], **args)
print("changed=%s %s" % (r.changed, r.message))
