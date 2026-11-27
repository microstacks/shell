#!/bin/sh
# Copyright 2026 Infranet Technologies, PBC
# Author: Ashish Thakwani
# SPDX-License-Identifier: BUSL-1.1
# Change Date: Four years after first public distribution of this version under BUSL-1.1.
# Change License: MPL-2.0 (see LICENSE).

set -eu

version=${MICROSTACKS_VERSION:-v0.1.0-alpha.2}
prefix=${MICROSTACKS_PREFIX:-/usr/local}
repository=${MICROSTACKS_RELEASE_BASE:-https://github.com/microstacks/shell/releases/download}
assets=${MICROSTACKS_RELEASE_DIR:-}
domain=microstacks.local
manager=http://127.0.6.7:1983
resolver=192.168.64.1
cli=no
temporary=$(mktemp -d "${TMPDIR:-/tmp}/microstacks-install.XXXXXX")

cleanup() {
	rm -rf "$temporary"
}
trap cleanup EXIT
trap 'exit 1' HUP INT TERM

fail() {
	printf 'Microstacks installation failed: %s\n' "$*" >&2
	exit 1
}

for option do
	case "$option" in
		--cli-only) cli=yes ;;
		*) fail "unknown option: $option" ;;
	esac
done

command -v curl >/dev/null 2>&1 || fail "curl is required"

if [ -n "$assets" ]; then
	[ -d "$assets" ] || fail "local release directory not found: $assets"
else
	case "$repository" in
		https://*) ;;
		*) fail "MICROSTACKS_RELEASE_BASE must use HTTPS" ;;
	esac
fi
case "$version" in
	v[0-9]*) ;;
	*) fail "MICROSTACKS_VERSION must be an exact release tag, such as v0.1.0-alpha.2" ;;
esac
case "$version" in
	*[!A-Za-z0-9.-]*) fail "invalid release tag: $version" ;;
esac

system=$(uname -s | tr '[:upper:]' '[:lower:]')
machine=$(uname -m)
# uname can report x86_64 when the installer runs through Rosetta.
if [ "$system" = darwin ] && [ "$(sysctl -n hw.optional.arm64 2>/dev/null || true)" = 1 ]; then
	machine=arm64
fi
case "$machine" in
	arm64|aarch64) architecture=arm64 ;;
	x86_64|amd64) architecture=amd64 ;;
	*) fail "unsupported architecture: $machine" ;;
esac
case "$system" in
	darwin) group=wheel ;;
	linux) group=root ;;
	*) fail "unsupported operating system: $system" ;;
esac
[ "$cli" = no ] || [ "$system" = darwin ] || fail "--cli-only is for updating a macOS installation"

base=${repository%/}/$version
if command -v shasum >/dev/null 2>&1; then
	hash=shasum
elif command -v sha256sum >/dev/null 2>&1; then
	hash=sha256sum
else
	fail "a SHA-256 utility is required"
fi

fetch() {
	if [ -n "$assets" ]; then
		cp "$assets/$1" "$temporary/$1"
	else
		curl -fsSL --proto '=https' --proto-redir '=https' --connect-timeout 15 --retry 2 "$base/$1" -o "$temporary/$1"
	fi
}

fingerprint() {
	if [ "$hash" = shasum ]; then
		output=$(shasum -a 256 "$1") || return 1
	else
		output=$(sha256sum "$1") || return 1
	fi
	printf '%s\n' "${output%% *}"
}

download() {
	printf 'Verifying %s...\n' "$1"
	fetch "$1" || fail "could not read $1 from ${assets:-$base}"
	fetch "$1.sha256" || fail "could not read the checksum for $1"
	actual=$(fingerprint "$temporary/$1") || fail "could not hash $1"
	expected=$(awk 'NR == 1 {print $1}' "$temporary/$1.sha256")
	[ "$actual" = "$expected" ] || fail "checksum verification failed for $1"
}

binary() {
	format=$(file -b "$temporary/$asset") || fail "could not inspect $asset"
	case "$architecture:$format" in
		arm64:Mach-O\ 64-bit\ executable\ arm64*|amd64:Mach-O\ 64-bit\ executable\ x86_64*) ;;
		*) fail "$asset does not contain the expected $architecture macOS executable: $format" ;;
	esac
}

ready() {
	curl --noproxy '*' -fs --max-time 2 "$manager/info" -o "$temporary/info.json" &&
		[ "$(plutil -extract Swarm.ControlAvailable raw -o - "$temporary/info.json" 2>/dev/null)" = true ] &&
		[ -n "$(dig +short +time=1 +tries=1 "@$resolver" com.microstacks.edge.local. A 2>/dev/null)" ]
}

wait_for_runtime() {
	attempts=60
	while [ "$attempts" -gt 0 ]; do
		if ready; then
			return
		fi
		attempts=$((attempts - 1))
		sleep 2
	done
	fail "the macOS runtime did not become ready: check the VM's Swarm manager and its DNS listener at $resolver"
}

if [ "$(id -u)" -eq 0 ]; then
	sudo=
else
	command -v sudo >/dev/null 2>&1 || fail "sudo is required"
	sudo=sudo
fi

asset=stack-${system}-${architecture}
stack=$prefix/bin/stack
download "$asset"
digest=$actual

if [ "$system" = darwin ]; then
	binary
	receipt=$prefix/share/microstacks/install.receipt
	managed=external
	recorded=no
	if [ -f "$receipt" ] && [ ! -L "$receipt" ] && [ "$(stat -f %u "$receipt")" = 0 ] &&
		grep -qx 'microstacks-install-v1' "$receipt"; then
		recorded=yes
	fi
	if [ "$cli" = yes ]; then
		[ "$recorded" = yes ] && [ -f "$stack" ] && [ ! -L "$stack" ] ||
			fail "--cli-only requires an existing installation at $prefix"
		installed=$(fingerprint "$stack") || fail "could not verify the installed CLI"
		grep -qx "sha256=$installed" "$receipt" || fail "the installed CLI has changed since installation"
	else
		package=microstacks-runtime-darwin-${architecture}.pkg
		resolver_file=/etc/resolver/$domain
		printf 'nameserver %s\nport 53\n' "$resolver" > "$temporary/resolver"
		if [ -L "$resolver_file" ] || { [ -e "$resolver_file" ] && ! cmp -s "$temporary/resolver" "$resolver_file"; }; then
			fail "$resolver_file already exists with different settings; leaving it unchanged"
		fi
		download "$package"
		printf 'Installing and starting the Microstacks Docker VM...\n'
		$sudo /usr/sbin/installer -pkg "$temporary/$package" -target / -dumplog ||
			fail "the macOS runtime package could not be installed; see /var/log/install.log"
		wait_for_runtime
		if [ ! -e "$resolver_file" ]; then
			$sudo mkdir -p /etc/resolver
			$sudo install -o root -g wheel -m 0644 "$temporary/resolver" "$resolver_file"
			managed=managed
		fi
	fi
	if [ "$recorded" = yes ] && grep -qx 'resolver=managed' "$receipt"; then
		managed=managed
	fi
fi

if [ "$cli" = no ]; then
	$sudo mkdir -p "$prefix/bin"
fi
$sudo install -o root -g "$group" -m 0755 "$temporary/$asset" "$stack"

if [ "$system" = darwin ]; then
	printf 'microstacks-install-v1\nsha256=%s\nresolver=%s\n' "$digest" "$managed" > "$temporary/install.receipt"
	if [ "$cli" = no ]; then
		$sudo mkdir -p "$prefix/share/microstacks"
	fi
	$sudo install -o root -g wheel -m 0644 "$temporary/install.receipt" "$receipt"
	if [ "$cli" = yes ]; then
		printf '\nMicrostacks CLI updated. The VM and resolver were not changed.\n'
	else
		printf '\nMicrostacks is ready. Run stack ps, or deploy a Block Stack with stack deploy STACK.\n'
	fi
else
	printf '\nMicrostacks CLI installed. Use an existing Docker Swarm manager, then run stack ps.\n'
fi
