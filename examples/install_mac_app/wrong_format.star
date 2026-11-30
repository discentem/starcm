load("starcm", "install_mac_dmg")

# Hello.zip is a zip, so asking install_mac_dmg for it is a mistake.
install_mac_dmg(
    "http://localhost:8000/examples/install_mac_app/files/Hello.zip",
    sha256 = "faf45b9af47191476d51349c15dc7a7c4a258cc141f36d017de72ccc7a3a5ca7",
    require_signature = False,
    label = "Hello",
)
