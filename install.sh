#!/bin/sh
# Copyright 2026 Infranet, PBC
# Author: Ashish Thakwani
# SPDX-License-Identifier: BUSL-1.1
# Change Date: Four years after first public distribution of this version under BUSL-1.1.
# Change License: MPL-2.0 (see LICENSE).


set -eu

version=${MICROSTACKS_VERSION:-v0.1.0-alpha.1}
prefix=${MICROSTACKS_PREFIX:-/usr/local}
temporary=$(mktemp -d "${TMPDIR:-/tmp}/microstacks-install.XXXXXX")

cleanup() {
	rm -rf "$temporary"
}
trap cleanup EXIT HUP INT TERM

fail() {
	printf 'Microstacks installation failed: %s\n' "$*" >&2
	exit 1
}

command -v curl >/dev/null 2>&1 || fail "curl is required"

system=$(uname -s | tr '[:upper:]' '[:lower:]')
machine=$(uname -m)
case "$machine" in
	arm64|aarch64) architecture=arm64 ;;
	x86_64|amd64) architecture=amd64 ;;
	*) fail "unsupported architecture: $machine" ;;
esac
case "$system" in
	darwin|linux) ;;
	*) fail "unsupported operating system: $system" ;;
esac

asset=stack-${system}-${architecture}
if [ "$version" = latest ]; then
	base=https://github.com/microstacks/cli/releases/latest/download
else
	base=https://github.com/microstacks/cli/releases/download/${version}
fi

printf 'Downloading %s...\n' "$asset"
curl -fsSL "$base/$asset" -o "$temporary/stack"
curl -fsSL "$base/$asset.sha256" -o "$temporary/stack.sha256"

if command -v shasum >/dev/null 2>&1; then
	actual=$(shasum -a 256 "$temporary/stack" | awk '{print $1}')
else
	command -v sha256sum >/dev/null 2>&1 || fail "a SHA-256 utility is required"
	actual=$(sha256sum "$temporary/stack" | awk '{print $1}')
fi
expected=$(awk '{print $1}' "$temporary/stack.sha256")
[ "$actual" = "$expected" ] || fail "checksum verification failed"

if [ "$(id -u)" -eq 0 ]; then
	sudo=
else
	command -v sudo >/dev/null 2>&1 || fail "sudo is required"
	sudo=sudo
fi

$sudo mkdir -p "$prefix/bin"
$sudo install -o root -g 0 -m 0755 "$temporary/stack" "$prefix/bin/stack"

cat <<'MESSAGE'

Microstacks CLI installed.

This alpha requires the single-node runtime bundle supplied with your alpha
invitation. Start that runtime, then verify it with:

  stack ps

MESSAGE
