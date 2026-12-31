#!/bin/sh
# Installs Maestro for this user only, without root: the program in ~/.local/bin and the entry in the app launcher.
# Run it again to update. Needs WebKitGTK 4.1 (webkit2gtk-4.1 on Arch, libwebkit2gtk-4.1-0 on Debian and Ubuntu).
set -e
cd "$(dirname "$0")"
data=${XDG_DATA_HOME:-$HOME/.local/share}
install -Dm755 maestro "$HOME/.local/bin/maestro"
install -Dm644 maestro.svg "$data/icons/hicolor/scalable/apps/maestro.svg"
install -Dm644 maestro.desktop "$data/applications/maestro.desktop"
command -v update-desktop-database >/dev/null && update-desktop-database "$data/applications" || true
echo "Maestro is installed in $HOME/.local/bin/maestro. Open it from the application menu."
