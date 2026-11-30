# SSH via Secretive (keys live in the Secure Enclave, unlocked with Touch ID).
#   starcm mac/ssh.star
#
# Keys are created in the Secretive app itself (they can't be exported or
# templated), so this only wires ssh to Secretive's agent socket.
load("starcm", "file", "path", "exec", "home_dir")

home = home_dir()

SOCKET = home + "/Library/Containers/com.maxgoedjen.Secretive.SecretAgent/Data/socket.ssh"

file(
    label = "~/.ssh dir config using Secretive agent",
    path = home + "/.ssh/config",
    content = """\
# >>> secretive >>>
Host *
    IdentityAgent "%s"
# <<< secretive <<<
""" % SOCKET,
    mode = 0o600,
    create_dirs = True,
)

# Launch Secretive's agent at login so the socket exists.
exec(
    label = "open Secretive",
    cmd = "open",
    args = ["-a", "Secretive"],
    not_if = path.exists(SOCKET),
)
