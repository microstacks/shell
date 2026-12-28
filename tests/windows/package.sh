#!/bin/sh
# Copyright 2026 Infranet Technologies, PBC
# SPDX-License-Identifier: BUSL-1.1

set -eu
[ "$#" -eq 3 ] || { echo 'usage: package.sh RELEASE_TAG OUTPUT_DIRECTORY OVERLAY_CHECKOUT' >&2; exit 2; }
version=$1
output=$2
overlay=$(cd "$3" && pwd)
printf '%s\n' "$version" | grep -Eq '^v[0-9]+\.[0-9]+\.[0-9]+-alpha(\.[0-9]+)?$' || {
    echo 'Expected a Microstacks alpha tag' >&2; exit 2;
}
mkdir -p "$output"
output=$(cd "$output" && pwd)
for arch in amd64 arm64; do
    GOOS=windows GOARCH=$arch CGO_ENABLED=0 go build -trimpath -buildvcs=false -ldflags '-s -w' \
        -o "$output/stack-windows-$arch.exe" ./cmd/stack-wsl
    GOWORK=off GOOS=windows GOARCH=$arch CGO_ENABLED=0 go -C "$overlay" build -trimpath -buildvcs=false -ldflags '-s -w' \
        -o "$output/edge-windows-$arch.exe" ./windows/bridge
    GOWORK=off GOOS=linux GOARCH=$arch CGO_ENABLED=0 go -C "$overlay" build -trimpath -buildvcs=false -ldflags '-s -w' \
        -o "$output/edge-linux-$arch" ./windows/bridge
done
hash() { shasum -a 256 "$1" | awk '{print $1}'; }
amd64=$(hash "$output/stack-windows-amd64.exe")
arm64=$(hash "$output/stack-windows-arm64.exe")
sed -e "s|@WINDOWS_RELEASE@|$version|g" -e "s|@WINDOWS_AMD64_SHA256@|sha256:$amd64|g" \
    -e "s|@WINDOWS_ARM64_SHA256@|sha256:$arm64|g" \
    -e "s|@WINDOWS_EDGE_AMD64_SHA256@|sha256:$(hash "$output/edge-windows-amd64.exe")|g" \
    -e "s|@WINDOWS_EDGE_ARM64_SHA256@|sha256:$(hash "$output/edge-windows-arm64.exe")|g" \
    -e "s|@WSL_EDGE_AMD64_SHA256@|sha256:$(hash "$output/edge-linux-amd64")|g" \
    -e "s|@WSL_EDGE_ARM64_SHA256@|sha256:$(hash "$output/edge-linux-arm64")|g" \
    install.ps1 > "$output/install.ps1"
(cd "$output" && for file in stack-windows-*.exe edge-windows-*.exe edge-linux-amd64 edge-linux-arm64 install.ps1; do
    shasum -a 256 "$file" > "$file.sha256"
done)
