# GUI apps from first-party vendor sources, no Homebrew.
#   starcm mac/apps.star
#
# install_mac_dmg() / install_mac_zip() are idempotent on the installed app's code signature: it does
# nothing if /Applications/<app>.app already satisfies the signer (Apple
# anchor, Developer ID chain, exact name + Team ID, untampered; add
# require_notarized = True per app to also demand notarization).
# Otherwise it fetches, verifies the STAGED copy, then swaps it in.
# Signers were read from the apps installed here (`codesign -dvv`).
load("starcm", "install_mac_dmg", "install_mac_zip", "vars")

# Floating "latest" URLs: the signature is the only trust anchor.
install_mac_dmg("https://discord.com/api/download?platform=osx",
    signer = "Developer ID Application: Discord, Inc. (53Q6R32WPB)", label = "Discord")

install_mac_zip("https://downloads.1password.com/mac/1Password.zip",
    signer = "Developer ID Application: AgileBits Inc. (2BUA8C4S2C)", label = "1Password")

install_mac_dmg("https://download.scdn.co/Spotify.dmg",
    signer = "Developer ID Application: Spotify (2FNC3A47ZF)", label = "Spotify")

install_mac_zip("https://update.code.visualstudio.com/latest/darwin-universal/stable",
    signer = "Developer ID Application: Microsoft Corporation (UBF8T346G9)", label = "Visual Studio Code")

install_mac_dmg("https://web.whatsapp.com/desktop/mac_native/release/?configuration=Release",
    signer = "Developer ID Application: WhatsApp Inc. (57T9237FN3)", label = "WhatsApp")

# Versioned vendor URLs: sha256-pinned AND signature-gated.
install_mac_dmg("https://release.files.ghostty.org/1.4.0/Ghostty.dmg",
    signer = "Developer ID Application: Mitchell Hashimoto (24VZTF6M5V)",
    sha256 = "3a02075dbd24318d778426af41dee5507d53ecc4578ede96912ec9ce6d18d3e8", label = "Ghostty")

install_mac_zip("https://github.com/maxgoedjen/secretive/releases/download/v4.0.0/Secretive.zip",
    signer = "Developer ID Application: Max Goedjen (Z72PRUAWF6)",
    sha256 = "877517e212938ffb7048bc7b6811e992194ba4b3eaa4dae36405b6303d1ac1fa", label = "Secretive")

# Rex: no public download URL known; pass one with --var rex_url=https://...
if vars.get("rex_url", ""):
    install_mac_dmg(vars["rex_url"], signer = "Developer ID Application: Superlogical, Inc. (AG92C3PT77)", label = "Rex")
