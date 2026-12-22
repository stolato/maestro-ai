#!/bin/sh
set -e
cd "$(dirname "$0")"
if [ "$(uname)" = Linux ]; then
	# The page is already built in frontend/dist, so go build makes the same program as wails build.
	# webkit2_41: current distributions ship WebKitGTK 4.1, not 4.0.
	go build -tags desktop,production,webkit2_41 -trimpath -ldflags "-s -w" -o build/bin/maestro "$@" .
	exit
fi
# Builds the app and signs it with the Apple Development certificate: macOS refuses notifications without it.
"$(go env GOPATH)/bin/wails" build "$@"
id=$(security find-identity -v -p codesigning | grep -oE '[0-9A-F]{40}' | head -1)
if [ -z "$id" ]; then echo "No signing certificate: the app works, but without notifications." >&2; fi
codesign --force --deep -s "${id:--}" build/bin/Maestro.app
