load("starcm", "install_binary", "platform", "vars")

# Terraform 1.17.0 for Apple silicon: Developer ID signed by HashiCorp
# (D38WU7D763) and notarized. Driven by --var flags so install_binary.md can
# try each case.
p = platform()
if (p.os, p.arch) != ("darwin", "arm64"):
    fail("this test needs an Apple silicon Mac, not %s/%s" % (p.os, p.arch))

args = {}
for name in ["signer", "sha256"]:
    if vars.get(name, ""):
        args[name] = vars[name]
if vars.get("require_notarized", "") == "true":
    args["require_notarized"] = True

r = install_binary(
    "https://releases.hashicorp.com/terraform/1.17.0/terraform_1.17.0_darwin_arm64.zip",
    extract    = "terraform",
    install_as = vars["bin_dir"] + "/terraform",
    label      = "terraform",
    **args
)
print("changed=%s %s" % (r.changed, r.message))
