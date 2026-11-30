load("starcm", "is_signed_by")

SIGNER = "Developer ID Application: Mitchell Hashimoto (24VZTF6M5V)"

# Nothing is installed at this path, so nothing there is signed by anyone.
print(is_signed_by("/Applications/NoSuchApp.app", SIGNER))
