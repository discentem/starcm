# System-level config that needs root.
#   sudo starcm mac/system.star
#
# Touch ID for sudo. pam_reattach makes it work inside tmux-like terminals
# such as Rex, where panes are run by a background server.
load("starcm", "file", "read_file", "exec", "path")

# pam_reattach is third-party and has no signed vendor binary (needs a source
# build), so it is only wired in if the .so already exists. Without it Touch ID
# works in normal terminals but not in tmux-like ones (Rex).
REATTACH = "/opt/homebrew/lib/pam/pam_reattach.so"
reattach_line = ("auth       optional       %s ignore_ssh\n" % REATTACH) if path.exists(REATTACH) else ""

file(
    label = "sudo_local: Touch ID",
    path = "/etc/pam.d/sudo_local",
    content = "# sudo_local: survives system updates, included by /etc/pam.d/sudo\n" +
              reattach_line +
              "auth       sufficient     pam_tid.so\n",
    mode = 0o444,
)

# Some Macs' /etc/pam.d/sudo lacks the include of sudo_local; without it the
# file above is ignored. Add it if missing.
sudo_conf = read_file("/etc/pam.d/sudo")
if "sudo_local" not in sudo_conf:
    exec(
        label = "include sudo_local from /etc/pam.d/sudo",
        cmd = "sh",
        args = [
            "-c",
            "cp /etc/pam.d/sudo /etc/pam.d/sudo.bak && " +
            "sed -i '' '2i\\\nauth       include      sudo_local\n' /etc/pam.d/sudo",
        ],
        check = True,
    )
