#!/bin/sh
# Packs build/bin/Maestro.app into the given DMG file.
set -e
root=$(cd "$(dirname "$0")/../.." && pwd)
dir=$(mktemp -d)
trap 'rm -rf "$dir"' EXIT
ditto "$root/build/bin/Maestro.app" "$dir/Maestro.app"
ln -s /Applications "$dir/Applications"
make() { hdiutil create -quiet -volname Maestro -srcfolder "$dir" -format UDZO -ov "$1"; }
make "$1" || { sleep 5; make "$1"; } # hdiutil sometimes fails with "Resource busy"
