#!/bin/sh
# Packs build/bin/maestro with its launcher entry, icon and installer into the tar.gz given as argument.
set -e
cd "$(dirname "$0")/../.."
dir=$(mktemp -d)/maestro
mkdir -p "$dir"
cp build/bin/maestro build/linux/install.sh build/linux/maestro.desktop "$dir/"
cp build/appicon.svg "$dir/maestro.svg"
tar -czf "$1" -C "$(dirname "$dir")" maestro
