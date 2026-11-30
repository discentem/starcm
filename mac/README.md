# Mac setup (no Homebrew)

Everything comes from the vendor and is verified before it is trusted.

```sh
starcm mac/apps.star         # Discord, 1Password, Spotify, VS Code, WhatsApp, Ghostty, Secretive
starcm mac/jj.star           # jj binary (sha256-pinned) + config
starcm mac/ssh.star          # ssh -> Secretive agent (Touch ID)
starcm mac/ghostty.star      # Ghostty config
sudo starcm mac/system.star  # Touch ID for sudo (use a Rex tab)
```

Apps use starcm's built-in `install_mac_dmg()` / `install_mac_zip()` (functions/macapp). An app is skipped only if the installed copy passes a strict code requirement
(Apple anchor, Developer ID chain, exact signer + Team ID, notarized, untampered).
Anything else (missing, modified, different signer) is reinstalled from the vendor, and
the download is verified in staging *before* touching /Applications.

Verified by running on this Mac: apps.star (VS Code installed, Team ID confirmed; second run skips all 35 steps), jj.star.
See PROPOSALS.md for starcm changes that would simplify this.
