# Ghostty terminal config.  starcm mac/ghostty.star
load("starcm", "file", "home_dir")

file(
    label = "ghostty config",
    path = home_dir() + "/.config/ghostty/config",
    content = """\
# Ghostty config (managed by starcm). See `ghostty +show-config --default --docs`.
font-size = 14
macos-option-as-alt = true
confirm-close-surface = false
""",
    create_dirs = True,
)
