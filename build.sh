#!/bin/sh
set -e
cd "$(dirname "$0")"
if [ "$(uname)" = Linux ]; then
	# The page is already built in frontend/dist, so go build makes the same program as wails build.
	# webkit2_41: current distributions ship WebKitGTK 4.1, not 4.0.
	go build -tags desktop,production,webkit2_41 -trimpath -ldflags "-s -w" -o build/bin/maestro "$@" .
	exit
fi
# Builds the app and signs it: macOS refuses notifications without a certificate. Developer ID is the one for other people's Macs;
# Apple Development is enough for this one.
"$(go env GOPATH)/bin/wails" build "$@"
app=build/bin/Maestro.app
ids=$(security find-identity -v -p codesigning)
id=$(echo "$ids" | grep "Developer ID Application" | grep -oE '[0-9A-F]{40}' | head -1)
if [ -n "$id" ]; then time=--timestamp; else time=--timestamp=none; id=$(echo "$ids" | grep -oE '[0-9A-F]{40}' | head -1); fi
if [ -z "$id" ]; then
	echo "No signing certificate: the app works, but without notifications." >&2
	codesign --force --deep -s - $app
	exit
fi
# The hardened runtime is what Apple asks of a notarized app. On here too, to find out early what it breaks.
codesign --force --deep --options runtime --entitlements build/darwin/entitlements.plist $time -s "$id" $app
