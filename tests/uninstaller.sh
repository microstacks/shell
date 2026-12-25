#!/bin/sh
# Copyright 2026 Infranet Technologies, PBC
# Author: Ashish Thakwani
# SPDX-License-Identifier: BUSL-1.1
# Change Date: Four years after first public distribution of this version under BUSL-1.1.
# Change License: MPL-2.0 (see LICENSE).

set -eu
root=$(CDPATH= cd -- "$(dirname -- "$0")/.." && pwd)
work=$(mktemp -d)
trap 'status=$?; if [ "$status" -ne 0 ] && [ -f "$work/output" ]; then cat "$work/output" >&2; fi; rm -rf "$work"; exit "$status"' EXIT
export work
mkdir -p "$work/bin" "$work/local/bin" "$work/home" "$work/resolver" "$work/LaunchDaemons"

sed -e "s|/usr/local|$work/local|g" -e "s|/etc/resolver|$work/resolver|g" \
	-e "s|/Library/LaunchDaemons|$work/LaunchDaemons|g" \
	-e 's|/usr/bin/security|security|g' \
	-e 's|/sbin/route|route|g' -e 's|/usr/sbin/arp|arp|g' "$root/uninstall.sh" > "$work/uninstall.sh"

cat > "$work/bin/stub" <<'SCRIPT'
#!/bin/sh
set -eu
case "${0##*/}" in
	uname) printf 'Darwin\n' ;;
	id) printf '12345\n' ;;
	stat) printf '0\n' ;;
	plutil)
		case "$2" in
			Label) grep -qx 'com.microstacks.sandbox' "$6" && printf 'com.microstacks.sandbox\n' ;;
			ProgramArguments.4) printf '%s\n' "$work/local/libexec/microstacks-alpha-dev" ;;
			*) exit 1 ;;
		esac ;;
	launchctl)
		case "$1" in
			print) test -f "$work/loaded" ;;
			bootout) rm "$work/loaded" ;;
			*) exit 1 ;;
		esac ;;
	curl) test "${busy:-no}" = yes ;;
	ps) cat "$work/processes" ;;
	pkgutil)
		case "$1" in
			--pkg-info) test -e "$work/package" ;;
			--forget) rm "$work/package" ;;
		esac ;;
	arp)
		case "$1" in
			-an) cat "$work/neighbors" ;;
			-d) : > "$work/neighbors" ;;
		esac ;;
	netstat) cat "$work/routes" ;;
	route) : > "$work/routes" ;;
	security)
		case "$1" in
			find-certificate) cat "$work/keychain" ;;
			remove-trusted-cert)
				test "$2" = -d && test "$3" = "$work/local/libexec/microstacks-alpha-dev/local-ca/root.crt"
				printf 'untrust\n' >> "$work/keychain-events" ;;
			delete-certificate)
				test "$2" = -Z && test "$3" = "$(cat "$work/ca-hash")" && test "$4" = /Library/Keychains/System.keychain
				sed "/^SHA-256 hash: $3\$/d" "$work/keychain" > "$work/keychain.changed"
				mv "$work/keychain.changed" "$work/keychain"
				printf 'delete-own-cert\n' >> "$work/keychain-events" ;;
			*) exit 1 ;;
		esac ;;
	sudo)
		printf '%s\n' "$*" >> "$work/events"
		if [ "$1" = kill ]; then
			awk -v pid="$3" '$1 != pid' "$work/processes" > "$work/remaining"
			mv "$work/remaining" "$work/processes"
		else
			exec "$@"
		fi ;;
	*) exit 1 ;;
esac
SCRIPT
chmod +x "$work/bin/stub"
for command in uname id stat plutil launchctl curl ps pkgutil arp netstat route sudo security; do
	ln -s stub "$work/bin/$command"
done

run() {
	HOME="$work/home" PATH="$work/bin:$PATH" MICROSTACKS_PREFIX="$work/local" \
		sh "$work/uninstall.sh" "$@" > "$work/output" 2>&1
}

state=$work/home/.microstacks
host=$state/host/microstacks-host
stack=$work/local/bin/stack
init=$work/local/bin/microstacks-init
resolver=$work/resolver/microstacks.local
mkdir -p "$host"
printf 'docker volumes\n' > "$host/host.raw"
printf 'legacy github.com/microstacks/cli\n' > "$stack"
printf 'legacy github.com/microstacks/init\n' > "$init"
printf 'nameserver 192.168.64.1\nport 53\n' > "$resolver"
printf 'nameserver 192.0.2.53\n' > "$work/resolver/unrelated.test"
printf '456\n' > "$host/edge-init.pid"
printf '123 /opt/bin/vfkit --device virtio-blk,path=%s/host.raw\n' "$host" > "$work/processes"
printf '456 microstacks-init --edge\n789 /bin/sleep 500\n' >> "$work/processes"
printf '? (192.168.64.3) at 52:54:0:44:0:1 on bridge100 permanent [bridge]\n' > "$work/neighbors"
printf '192.168.64.3 192.168.64.1 UHS bridge100\n' > "$work/routes"

run --legacy --dry-run
test ! -e "$work/events"
test -e "$host/host.raw" && test -e "$stack" && test -e "$resolver"
grep -q 'Stop Microstacks process 456' "$work/output"
grep -q 'Back up' "$work/output"
grep -q 'pinned Microstacks guest route' "$work/output"

run --legacy
test ! -e "$state" && test ! -e "$stack" && test ! -e "$resolver" && test ! -e "$init"
test "$(cat "$work/processes")" = '789 /bin/sleep 500'
test -f "$work/resolver/unrelated.test"
test -f "$state".backup.*/.microstacks/host/microstacks-host/host.raw
test ! -s "$work/neighbors" && test ! -s "$work/routes"

run --legacy
grep -q 'No matching Microstacks installation found' "$work/output"

mkdir -p "$host"
printf 'new data\n' > "$host/host.raw"
printf 'unrelated replacement\n' > "$stack"
printf 'nameserver 127.0.0.1\n' > "$resolver"
if busy=yes run --legacy --purge; then
	echo 'uninstaller removed state while the manager was still answering' >&2
	exit 1
fi
test -f "$host/host.raw"
busy=no run --legacy --purge
test ! -e "$state"
test -f "$resolver" && test -f "$stack"

receipt=$work/local/share/microstacks/install.receipt
runtime=$work/local/libexec/microstacks-alpha-dev
mkdir -p "$work/local/share/microstacks" "$runtime/state"
printf 'alpha runtime data\n' > "$runtime/state/host.raw"
printf '321 microstacks-init --edge --board-registry %s/state/.microstacks/vectors.json --dns-port 53\n' "$runtime" >> "$work/processes"
: > "$work/package"
printf 'alpha CLI\n' > "$stack"
digest=$(shasum -a 256 "$stack" | awk '{print $1}')
printf 'microstacks-install-v1\nsha256=%s\nresolver=external\n' "$digest" > "$receipt"
run
test ! -e "$stack" && test ! -e "$receipt" && test ! -e "$work/package"
test "$(cat "$work/processes")" = '789 /bin/sleep 500'
test -f "$resolver"
test -f "$runtime".backup.*/microstacks-alpha-dev/state/host.raw

mkdir -p "$runtime/state"
printf 'bundle runtime data\n' > "$runtime/state/host.raw"
printf 'microstacks-runtime-v1\nsha256=fixture\n' > "$runtime/runtime.receipt"
mkdir "$runtime/local-ca"
/usr/bin/openssl req -new -x509 -newkey ec -pkeyopt ec_paramgen_curve:prime256v1 -nodes -days 1 \
	-subj '/CN=Fixture local CA' -keyout "$work/unused.key" -out "$runtime/local-ca/root.crt" >/dev/null 2>&1
ca_hash=$(/usr/bin/openssl x509 -in "$runtime/local-ca/root.crt" -noout -sha256 -fingerprint | sed 's/^[^=]*=//' | tr -d ':')
printf '%s\n' "$ca_hash" > "$work/ca-hash"
printf 'microstacks-local-ca-v1\nsha256=%s\n' "$ca_hash" > "$runtime/local-ca.receipt"
printf 'SHA-256 hash: %s\nSHA-256 hash: UNRELATED\n' "$ca_hash" > "$work/keychain"
job=$work/LaunchDaemons/com.microstacks.sandbox.plist
printf 'unowned\n' > "$job"
if run --purge; then
	echo 'uninstaller removed an unowned startup job' >&2
	exit 1
fi
test -f "$runtime/state/host.raw" && test -f "$job"
printf 'com.microstacks.sandbox\n' > "$job"
: > "$work/loaded"
run --dry-run
grep -q 'Unload Sandbox startup job' "$work/output"
grep -q 'Remove Microstacks local CA trust' "$work/output"
test ! -e "$work/keychain-events"
test -f "$work/loaded" && test -f "$job"
run
test ! -e "$runtime"
test "$(cat "$work/keychain-events")" = 'untrust
delete-own-cert'
test "$(cat "$work/keychain")" = 'SHA-256 hash: UNRELATED'
test ! -e "$job" && test ! -e "$work/loaded"
grep -ql 'bundle runtime data' "$runtime".backup.*/microstacks-alpha-dev/state/host.raw
! grep -q 'Forget package receipt' "$work/output"
printf 'Uninstaller fixtures passed (preview, backup, active manager guard, purge, bundle, and receipt ownership).\n'
