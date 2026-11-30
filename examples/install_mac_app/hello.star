load("starcm", "install_mac_zip", "vars")

# Hello.zip holds a tiny unsigned app, so there's no signature to check: the
# sha256 pin is what verifies it. It's served over plain http by the test
# server, which install_mac_zip only accepts under --allow-insecure-http.
r = install_mac_zip(
    "http://localhost:8000/examples/install_mac_app/files/Hello.zip",
    sha256 = "faf45b9af47191476d51349c15dc7a7c4a258cc141f36d017de72ccc7a3a5ca7",
    require_signature = False,
    dest = vars["dest"],
    label = "Hello",
)
print("changed=%s" % r.changed)
