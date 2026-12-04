#!/bin/sh
# Copyright 2026 Infranet Technologies, PBC
# Author: Ashish Thakwani
# SPDX-License-Identifier: BUSL-1.1
# Change Date: Four years after first public distribution of this version under BUSL-1.1.
# Change License: MPL-2.0 (see LICENSE).

set -eu
root=$(CDPATH= cd -- "$(dirname -- "$0")/.." && pwd)
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
export work
mkdir -p "$work/bin" "$work/assets" "$work/resolver"

# Redirect the Mac's two fixed system paths into this disposable fixture.
sed -e "s|/usr/sbin/installer|$work/bin/pkg-install|g" \
	-e "s|/etc/resolver|$work/resolver|g" "$root/install.sh" > "$work/install.sh"

cat > "$work/bin/stub" <<'SCRIPT'
#!/bin/sh
set -eu
case "${0##*/}" in
	uname)
		case "$1" in
			-s) printf '%s\n' "$fixture_system" ;;
			-m) printf '%s\n' "${fixture_machine:-arm64}" ;;
		esac ;;
	sysctl) printf '%s\n' "${fixture_silicon:-1}" ;;
	file) printf '%s\n' "${fixture_format:-Mach-O 64-bit executable arm64}" ;;
	stat) printf '%s\n' 0 ;;
	id) printf '%s\n' 12345 ;;
	sudo) exec "$@" ;;
	curl)
		for item do
			case "$item" in
				https://*|http://*) url=$item ;;
			esac
		done
		for item do destination=$item; done
		case "$url" in
			http://127.0.6.7:1983/info)
				printf 'manager\n' >> "$work/events"
				test "${fixture_ready:-yes}" = yes
				printf '{}\n' > "$destination" ;;
			https://fixture.example/releases/v0.1.0-alpha.2/*)
				cp "$work/assets/${url##*/}" "$destination" ;;
			*) exit 1 ;;
		esac ;;
	plutil) printf 'true\n' ;;
	dig)
		printf 'dns\n' >> "$work/events"
		printf '192.168.64.1\n' ;;
	pkg-install)
		test "$1" = -pkg
		test -s "$2"
		test "$3" = -target
		test "$4" = /
		test "$5" = -dumplog
		printf 'package\n' >> "$work/events" ;;
	install)
		printf '%s\n' "install:${7##*/}" >> "$work/events"
		cp "$7" "$8" ;;
	sleep) : ;;
	*) exit 1 ;;
esac
SCRIPT
chmod +x "$work/bin/stub"
for command in uname sysctl file stat id sudo curl plutil dig pkg-install install sleep; do
	ln -s stub "$work/bin/$command"
done

for asset in stack-darwin-arm64 stack-linux-arm64 microstacks-runtime-darwin-arm64.pkg; do
	printf 'fixture: github.com/microstacks/shell %s\n' "$asset" > "$work/assets/$asset"
	if command -v shasum >/dev/null 2>&1; then
		shasum -a 256 "$work/assets/$asset" > "$work/assets/$asset.sha256"
	else
		sha256sum "$work/assets/$asset" > "$work/assets/$asset.sha256"
	fi
done

run() (
	fixture_system=$1 fixture_ready=$2
	shift 2
	export fixture_system fixture_ready
	PATH="$work/bin:$PATH" \
		MICROSTACKS_PREFIX="$work/prefix" MICROSTACKS_VERSION=v0.1.0-alpha.2 \
		MICROSTACKS_RELEASE_DIR=${fixture_assets:-} \
		MICROSTACKS_RELEASE_BASE=https://fixture.example/releases \
		sh "$work/install.sh" "$@" > "$work/output" 2>&1
)

(run Linux yes --cli-only)
test "$(cat "$work/events")" = 'install:stack-linux-arm64'
test ! -e "$work/resolver/microstacks.local"

: > "$work/events"
(fixture_assets="$work/assets" run Linux yes --cli-only)
test "$(cat "$work/events")" = 'install:stack-linux-arm64'

: > "$work/events"
(fixture_machine=x86_64 run Darwin yes)
test "$(cat "$work/events")" = 'package
manager
dns
install:resolver
install:stack-darwin-arm64
install:install.receipt'
test "$(cat "$work/resolver/microstacks.local")" = 'nameserver 192.168.64.1
port 53'
grep -qx 'resolver=managed' "$work/prefix/share/microstacks/install.receipt"

: > "$work/events"
run Darwin yes
test "$(cat "$work/events")" = 'package
manager
dns
install:stack-darwin-arm64
install:install.receipt'
grep -qx 'resolver=managed' "$work/prefix/share/microstacks/install.receipt"

: > "$work/events"
if (fixture_format='Mach-O 64-bit executable x86_64' run Darwin yes); then
	echo "installer accepted an Intel executable labeled ARM64" >&2
	exit 1
fi
test ! -s "$work/events"
grep -q 'does not contain the expected arm64 macOS executable' "$work/output"

: > "$work/events"
(fixture_machine=x86_64 run Darwin no --cli-only)
test "$(cat "$work/events")" = 'install:stack-darwin-arm64
install:install.receipt'
test "$(cat "$work/resolver/microstacks.local")" = 'nameserver 192.168.64.1
port 53'
grep -qx 'resolver=managed' "$work/prefix/share/microstacks/install.receipt"

: > "$work/events"
printf 'different CLI\n' >> "$work/prefix/bin/stack"
if run Darwin yes --cli-only; then
	echo "CLI update accepted a modified installation" >&2
	exit 1
fi
test ! -s "$work/events"
grep -q 'installed CLI has changed' "$work/output"

: > "$work/events"
printf 'nameserver 127.0.0.1\n' > "$work/resolver/microstacks.local"
if run Darwin yes; then
	echo "installer accepted an existing conflicting resolver" >&2
	exit 1
fi
test ! -s "$work/events"
grep -q 'leaving it unchanged' "$work/output"
test "$(cat "$work/resolver/microstacks.local")" = 'nameserver 127.0.0.1'
rm "$work/resolver/microstacks.local"

: > "$work/events"
if run Darwin no; then
	echo "installer reported success without a ready manager" >&2
	exit 1
fi
test ! -e "$work/resolver/microstacks.local"
grep -q 'did not become ready' "$work/output"

: > "$work/events"
printf 'changed after hashing\n' >> "$work/assets/microstacks-runtime-darwin-arm64.pkg"
if run Darwin yes; then
	echo "installer accepted an invalid checksum" >&2
	exit 1
fi
test ! -s "$work/events"
grep -q 'checksum verification failed' "$work/output"
printf 'Installer fixtures passed (HTTPS and local assets, macOS setup, reinstall, architecture check, CLI-only update, resolver conflict, readiness failure, checksum failure).\n'
