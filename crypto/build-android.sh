#!/usr/bin/env bash
set -euo pipefail
cd -- "$(dirname -- "${BASH_SOURCE[0]}")"
export GOFLAGS="${GOFLAGS:+$GOFLAGS }-buildvcs=false"

# Use the same mobile version for gomobile, gobind and the linked Go runtime.
mobile_tools=$(mktemp -d)
trap 'rm -rf -- "$mobile_tools"' EXIT
export PATH="$mobile_tools:$PATH"
go build -o "$mobile_tools/gomobile" golang.org/x/mobile/cmd/gomobile
go build -o "$mobile_tools/gobind" golang.org/x/mobile/cmd/gobind
gomobile bind \
    -target="${GOMOBILE_TARGET:-android/arm64}" \
    -androidapi="${ANDROID_API:-30}" \
    -o zk-ban-bench.aar \
    . github.com/akakou/zk-ban-android
