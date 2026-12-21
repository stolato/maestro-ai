#!/bin/sh
# Builds the app and signs it with the Apple Development certificate: macOS refuses notifications without it.
set -e
cd "$(dirname "$0")"
"$(go env GOPATH)/bin/wails" build "$@"
id=$(security find-identity -v -p codesigning | grep -oE '[0-9A-F]{40}' | head -1)
if [ -z "$id" ]; then echo "No signing certificate: the app works, but without notifications." >&2; fi
codesign --force --deep -s "${id:--}" build/bin/Maestro.app
