#!/bin/sh
# Copyright 2026 Infranet Technologies, PBC
# SPDX-License-Identifier: BUSL-1.1

set -eu
[ "$#" -eq 2 ] || { echo 'usage: package.sh RELEASE_TAG OUTPUT_DIRECTORY' >&2; exit 2; }
version=$1
output=$2
printf '%s\n' "$version" | grep -Eq '^v[0-9]+\.[0-9]+\.[0-9]+-alpha(\.[0-9]+)?$' || {
    echo 'Expected a Microstacks alpha tag' >&2; exit 2;
}
mkdir -p "$output"
output=$(cd "$output" && pwd)
hash() { shasum -a 256 "$1" | awk '{print $1}'; }
edge=$(cat .github/windows-edge-artifact)
revision=$(cat .github/windows-edge-overlay-ref)
printf '%s\n' "$edge" | grep -Eq '^registry-1\.docker\.io/microstacks/sandbox@sha256:[0-9a-f]{64}$' || {
    echo 'Expected a digest-pinned Windows edge artifact' >&2; exit 2;
}
printf '%s\n' "$revision" | grep -Eq '^[0-9a-f]{40}$' || {
    echo 'Expected a Windows edge source revision' >&2; exit 2;
}
helpers=$(mktemp -d)
trap 'rm -rf "$helpers"' EXIT
printf '{}\n' > "$helpers/anonymous.json"
oras manifest fetch --registry-config "$helpers/anonymous.json" "$edge" > "$helpers/manifest.json"
[ "sha256:$(hash "$helpers/manifest.json")" = "${edge#*@}" ] || {
    echo 'Windows edge manifest digest mismatch' >&2; exit 1;
}
jq -e --arg revision "$revision" '
    .artifactType == "application/vnd.microstacks.windows-edge.v1" and
    .annotations["org.opencontainers.image.revision"] == $revision and
    ([.layers[] | select(.mediaType == "application/octet-stream") |
        .annotations["org.opencontainers.image.title"]] | sort) ==
        ["edge-linux-amd64", "edge-linux-arm64", "edge-windows-amd64.exe", "edge-windows-arm64.exe"]
' "$helpers/manifest.json" >/dev/null || {
    echo 'Windows edge artifact type, source revision, or binary set does not match' >&2; exit 1;
}
oras pull --registry-config "$helpers/anonymous.json" --output "$helpers/edge" "$edge"
for arch in amd64 arm64; do
    GOOS=windows GOARCH=$arch CGO_ENABLED=0 go build -trimpath -buildvcs=false -ldflags '-s -w' \
        -o "$output/stack-windows-$arch.exe" ./cmd/stack-wsl
    install -m 0755 "$helpers/edge/edge-windows-$arch.exe" "$output/edge-windows-$arch.exe"
    install -m 0755 "$helpers/edge/edge-linux-$arch" "$output/edge-linux-$arch"
done
amd64=$(hash "$output/stack-windows-amd64.exe")
arm64=$(hash "$output/stack-windows-arm64.exe")
sed -e "s|@WINDOWS_RELEASE@|$version|g" -e "s|@WINDOWS_AMD64_SHA256@|sha256:$amd64|g" \
    -e "s|@WINDOWS_ARM64_SHA256@|sha256:$arm64|g" \
    -e "s|@WINDOWS_EDGE_AMD64_SHA256@|sha256:$(hash "$output/edge-windows-amd64.exe")|g" \
    -e "s|@WINDOWS_EDGE_ARM64_SHA256@|sha256:$(hash "$output/edge-windows-arm64.exe")|g" \
    -e "s|@WSL_EDGE_AMD64_SHA256@|sha256:$(hash "$output/edge-linux-amd64")|g" \
    -e "s|@WSL_EDGE_ARM64_SHA256@|sha256:$(hash "$output/edge-linux-arm64")|g" \
    install.ps1 > "$output/install.ps1"
install -m 0644 uninstall.ps1 "$output/uninstall.ps1"
(cd "$output" && for file in stack-windows-*.exe edge-windows-*.exe edge-linux-amd64 edge-linux-arm64 install.ps1 uninstall.ps1; do
    shasum -a 256 "$file" > "$file.sha256"
done)
