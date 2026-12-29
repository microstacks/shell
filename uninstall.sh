#!/bin/sh
# Copyright 2026 Infranet Technologies, PBC
# Author: Ashish Thakwani
# SPDX-License-Identifier: BUSL-1.1
# Change Date: Four years after first public distribution of this version under BUSL-1.1.
# Change License: MPL-2.0 (see LICENSE).

set -eu

dry=no
legacy=no
purge=no
cli_only=no
prefix=${MICROSTACKS_PREFIX:-/usr/local}
receipt=$prefix/share/microstacks/install.receipt
resolver=/etc/resolver/microstacks.local
runtime=/usr/local/libexec/microstacks-alpha-dev
package=com.microstacks.alpha-runtime-local
label=com.microstacks.sandbox
plist=/Library/LaunchDaemons/$label.plist

fail() {
	printf 'Microstacks uninstall: %s\n' "$*" >&2
	exit 1
}

for option do
	case "$option" in
		--dry-run) dry=yes ;;
		--legacy) legacy=yes ;;
		--purge) purge=yes ;;
		--cli-only) cli_only=yes ;;
		-h|--help)
			printf 'Usage: sh uninstall.sh [--dry-run] [--cli-only | --legacy | --purge]\n'
			printf 'Linux: use --cli-only to keep the local runtime running. Docker data is preserved.\n'
			printf 'macOS: use --legacy for the old per-user install. State is backed up unless --purge is given.\n'
			exit 0 ;;
		*) fail "unknown option: $option" ;;
	esac
done

case "$prefix" in /*) ;; *) fail "MICROSTACKS_PREFIX must be an absolute path" ;; esac
case "$prefix/" in */../*|*/./*) fail "MICROSTACKS_PREFIX must not contain . or .." ;; esac

exists() { [ -e "$1" ] || [ -L "$1" ]; }

file() { [ -f "$1" ] && [ ! -L "$1" ]; }

signature() { file "$1" && LC_ALL=C grep -aqF "$2" "$1"; }

linux_root() {
	if [ "$(id -u)" -eq 0 ]; then "$@"; else sudo "$@"; fi
}

linux_docker() {
	set -- env -u DOCKER_HOST -u DOCKER_CONTEXT -u DOCKER_API_VERSION docker --host "unix://$socket" "$@"
	if [ "$dry" = no ]; then linux_root "$@"; else "$@"; fi
}

linux_uninstall() {
	[ "$legacy$purge" = nono ] || fail "--legacy and --purge are only supported on macOS"
	stack=$prefix/bin/stack
	unit=/etc/systemd/system/microstacks-dns.service
	socket=/var/run/docker.sock
	cli=no
	dns=no
	agent=
	if exists "$stack"; then
		if signature "$stack" 'github.com/microstacks/shell' && [ "$(stat -c %u "$stack")" = 0 ]; then
			cli=yes
		else
			printf 'Leave unrecognized executable %s\n' "$stack"
		fi
	fi
	if [ "$cli_only" = no ] && exists "$unit"; then
		if file "$unit" && [ "$(stat -c %u "$unit")" = 0 ] &&
			grep -Fxq '# Managed by Microstacks.' "$unit" &&
			grep -Eq '^ExecStart=[^ ]+ link set dev microstacks-dns alias microstacks-dns-managed$' "$unit" &&
			grep -Eq '^ExecStart=[^ ]+ dns microstacks-dns 127\.0\.6\.53$' "$unit"; then
			dns=yes
		else
			printf 'Leave unrecognized DNS service %s\n' "$unit"
		fi
	fi
	if [ "$dry" = yes ]; then
		printf 'Dry run: no changes will be made.\n'
	elif [ "$cli$dns" != nono ] || { [ "$cli_only" = no ] && [ -S "$socket" ]; }; then
		if [ "$cli_only" = no ]; then
			printf 'Removing the local runtime takes Microstacks apps on this node offline. Docker, Swarm services, and volumes are preserved.\n'
		fi
		if [ "$(id -u)" -ne 0 ]; then
			command -v sudo >/dev/null 2>&1 || fail "sudo is required"
			printf 'Administrator access is required to uninstall Microstacks. Press Ctrl+C to cancel.\n'
			sudo -v || fail "administrator access was not granted"
		fi
	fi
	if [ "$cli_only" = no ]; then
		if [ -S "$socket" ]; then
			agent=$(linux_docker container ls --all --no-trunc \
				--filter 'name=^/microstacks-host-overlay$' --filter 'label=com.microstacks.managed=true' \
				--format '{{.ID}}') || {
				[ "$dry" = yes ] || fail "could not inspect local Docker; use --cli-only to leave it alone"
				printf 'Could not inspect local Docker without administrator access.\n'
			}
			case "$agent" in
				'') ;;
				*[!0-9a-f]*) fail "unexpected host Overlay container ID" ;;
				*) [ "${#agent}" = 64 ] || fail "unexpected host Overlay container ID" ;;
			esac
		elif command -v docker >/dev/null 2>&1; then
			printf 'Local Docker is not running; any host Overlay container was left alone.\n'
		fi
	fi
	if [ "$dns" = yes ]; then
		printf 'Disable Microstacks split DNS and remove %s\n' "$unit"
		if [ "$dry" = no ]; then
			linux_root systemctl disable --now microstacks-dns.service || fail "could not disable Microstacks split DNS"
			linux_root rm -f -- "$unit"
			linux_root systemctl daemon-reload || fail "could not reload systemd"
		fi
	fi
	if [ -n "$agent" ]; then
		printf 'Remove managed host Overlay container\n'
		if [ "$dry" = no ]; then
			linux_docker container stop "$agent" || fail "could not stop host Overlay"
			linux_docker container rm "$agent" || fail "could not remove host Overlay"
		fi
	fi
	if [ "$cli" = yes ]; then
		printf 'Remove %s\n' "$stack"
		if [ "$dry" = no ]; then linux_root rm -f -- "$stack"; fi
	fi
	if [ "$cli$dns" = nono ] && [ -z "$agent" ]; then
		printf 'No matching Microstacks installation found.\n'
	fi
}

case "$(uname -s)" in
	Linux) linux_uninstall; exit 0 ;;
	Darwin)
		[ "$cli_only" = no ] || fail "--cli-only is only supported on Linux"
		[ "$(id -u)" -ne 0 ] || fail "run as your normal macOS user; the script calls sudo when needed" ;;
	*) fail "this uninstaller supports Linux and macOS" ;;
esac

remove() {
	printf 'Remove %s\n' "$1"
	if [ "$dry" = no ]; then
		sudo rm -f -- "$1"
	fi
}

untrust_sandbox_ca() {
	ca_receipt=$runtime/local-ca.receipt
	exists "$ca_receipt" || return 0
	file "$ca_receipt" && [ "$(stat -f %u "$ca_receipt")" = 0 ] &&
		grep -qx 'microstacks-local-ca-v1' "$ca_receipt" || fail "untrusted local CA receipt: $ca_receipt"
	ca_hash=$(sed -n 's/^sha256=//p' "$ca_receipt")
	case "$ca_hash" in *[!A-F0-9]*) fail "invalid local CA fingerprint" ;; esac
	[ "${#ca_hash}" = 64 ] || fail "invalid local CA fingerprint length"
	printf 'Remove Microstacks local CA trust (%s)\n' "$ca_hash"
	[ "$dry" = no ] || return 0
	keychain=/Library/Keychains/System.keychain
	if ! /usr/bin/security find-certificate -a -Z "$keychain" 2>/dev/null | grep -Fxq "SHA-256 hash: $ca_hash"; then
		return 0
	fi
	certificate=$runtime/local-ca/root.crt
	fingerprint_line=$(sudo /usr/bin/openssl x509 -in "$certificate" -noout -sha256 -fingerprint) ||
		fail "could not verify the recorded local CA certificate"
	fingerprint=$(printf '%s' "${fingerprint_line#*=}" | tr -d ':' | tr 'a-f' 'A-F')
	[ "$fingerprint" = "$ca_hash" ] || fail "local CA certificate does not match its receipt"
	sudo /usr/bin/security remove-trusted-cert -d "$certificate" || fail "could not remove local CA trust"
	sudo /usr/bin/security delete-certificate -Z "$ca_hash" "$keychain" || fail "could not remove the local CA certificate"
}

startup() {
	exists "$plist" || return 0
	file "$plist" && [ "$(stat -f %u "$plist")" = 0 ] &&
		[ "$(plutil -extract Label raw -o - "$plist")" = "$label" ] &&
		[ "$(plutil -extract ProgramArguments.4 raw -o - "$plist")" = "$runtime" ] ||
		fail "unrecognized Sandbox startup job: $plist"
	printf 'Unload Sandbox startup job %s\n' "$label"
	if [ "$dry" = no ] && sudo launchctl print "system/$label" >/dev/null 2>&1; then
		sudo launchctl bootout "system/$label" || fail "could not unload Sandbox startup job"
	fi
	remove "$plist"
}

archive() {
	if ! exists "$1"; then return; fi
	[ -d "$1" ] && [ ! -L "$1" ] || fail "refusing to move or remove $1"
	if [ "$purge" = yes ]; then
		printf 'Purge %s (includes VM disks and volumes)\n' "$1"
		if [ "$dry" = no ]; then sudo rm -rf -- "$1"; fi
	else
		printf 'Back up %s to %s.backup.*\n' "$1" "$1"
		if [ "$dry" = no ]; then
			backup=$(sudo mktemp -d "$1.backup.XXXXXXXX")
			sudo mv -- "$1" "$backup/"
			printf 'Backup: %s/%s\n' "$backup" "${1##*/}"
		fi
	fi
}

pidfile() {
	if [ ! -L "$1" ]; then
		if [ "$dry" = yes ]; then
			cat "$1" 2>/dev/null || true
		else
			sudo cat "$1" 2>/dev/null || true
		fi
	fi
}

processes() {
	snapshot=$(ps -axww -o pid= -o command=) || return 1
	for host in "$state/host/microstacks-host" "$state/host/microstacks-kubernetes-host"; do
		[ "$legacy" = yes ] || [ "${host##*/}" = microstacks-host ] || continue
		edge=$(pidfile "$host/edge-init.pid")
		printf '%s\n' "$snapshot" | awk -v disk="$host/host.raw" -v binary="$init" -v edge="$edge" -v registry="$state/vectors.json" '
			$2 ~ /(^|\/)vfkit$/ && index($0 " ", "virtio-blk,path=" disk " ") {
				print $1
			}
			$0 ~ /(^|[[:space:]])--edge([[:space:]]|$)/ &&
				($2 == binary || ($2 == "microstacks-init" &&
					($1 == edge || index($0 " ", "--board-registry " registry " ")))) {
				print $1
			}'
	done | sort -un
}

stop() {
	pids=$(processes) || fail "could not inspect VM and edge processes"
	for pid in $pids; do
		case "$pid" in ''|*[!0-9]*) fail "invalid process ID: $pid" ;; esac
		[ "$pid" -gt 1 ] || fail "refusing to stop PID $pid"
		printf 'Stop Microstacks process %s\n' "$pid"
		if [ "$dry" = no ]; then
			# A PID from an old pidfile may already have been reused.
			current=$(processes) || fail "could not inspect VM and edge processes"
			if printf '%s\n' "$current" | grep -qx "$pid"; then
				sudo kill -TERM "$pid" || fail "could not stop process $pid"
			fi
		fi
	done
	if [ "$dry" = yes ]; then return; fi
	tries=15
	while :; do
		current=$(processes) || fail "could not inspect VM and edge processes"
		[ -n "$current" ] || break
		[ "$tries" -gt 0 ] || fail "the runtime is still running; no files or disks were removed"
		tries=$((tries - 1))
		sleep 1
	done
	for endpoint in $endpoints; do
		if curl --noproxy '*' -fs --connect-timeout 1 --max-time 2 "$endpoint" >/dev/null; then
			fail "$endpoint is still answering; no files or disks were removed"
		fi
	done
}

resolver_matches() {
	file "$resolver" && printf 'nameserver 192.168.64.1\nport 53\n' | cmp -s - "$resolver"
}

pinned() {
	# The legacy vfkit bootstrap installed a scoped, permanent ARP entry and a
	# host route to the guest. An address match alone does not prove ownership.
	arp -an -i bridge100 2>/dev/null | awk -v mac="$2" -v guest="($1)" '
		$2 == guest && $3 == "at" && $5 == "on" && $6 == "bridge100" &&
			/permanent/ {
				n = split(tolower($4), parts, ":")
				if (n != 6) next
				for (i = 1; i <= n; i++) if (length(parts[i]) == 1) parts[i] = "0" parts[i]
				seen = parts[1]
				for (i = 2; i <= n; i++) seen = seen ":" parts[i]
				if (seen == mac) found = 1
			}
		END {exit !found}'
}

route() {
	pinned "$1" "$2" || return 0
	printf 'Remove pinned Microstacks guest neighbor %s on bridge100\n' "$1"
	if netstat -rn -f inet | awk -v guest="$1" '
		$1 == guest && $2 == "192.168.64.1" && $4 == "bridge100" && $3 ~ /H/ {found = 1}
		END {exit !found}'; then
		printf 'Remove pinned Microstacks guest route %s via 192.168.64.1\n' "$1"
		if [ "$dry" = no ]; then
			sudo /sbin/route -n delete -host "$1" 192.168.64.1 ||
				fail "could not remove the pinned route for $1"
		fi
	fi
	if [ "$dry" = no ] && pinned "$1" "$2"; then
		sudo /usr/sbin/arp -d "$1" ifscope bridge100 ||
			fail "could not remove the pinned neighbor for $1"
	fi
}

cli=no
dns=no
installed=no
forget=no
if [ "$legacy" = yes ]; then
	receipt=
	case "$HOME" in /*) ;; *) fail "HOME must be absolute for legacy uninstall" ;; esac
	state=$HOME/.microstacks
	stack=/usr/local/bin/stack
	init=/usr/local/bin/microstacks-init
	endpoints='http://127.0.6.7:1983/_ping http://127.0.7.6:1983/_ping'
	if signature "$stack" 'github.com/microstacks/cli'; then cli=yes; fi
	if signature "$init" 'github.com/microstacks/init'; then installed=yes; fi
	if [ "$cli" = yes ] || [ "$installed" = yes ] || exists "$state"; then dns=yes; fi
else
	state=$runtime/state/.microstacks
	stack=$prefix/bin/stack
	init=$runtime/bin/microstacks-init
	endpoints=http://127.0.6.7:1983/_ping
	if exists "$receipt"; then
		file "$receipt" && [ "$(stat -f %u "$receipt")" = 0 ] || fail "untrusted receipt: $receipt"
		grep -qx 'microstacks-install-v1' "$receipt" || fail "unknown receipt format: $receipt"
		digest=$(sed -n 's/^sha256=//p' "$receipt")
		if file "$stack" && [ "$(shasum -a 256 "$stack" | awk '{print $1}')" = "$digest" ]; then
			cli=yes
		elif exists "$stack"; then
			printf 'Leave modified or replaced executable %s\n' "$stack"
		fi
		if grep -qx 'resolver=managed' "$receipt"; then dns=yes; fi
	fi
	if pkgutil --pkg-info "$package" >/dev/null 2>&1; then forget=yes; fi
	if exists "$runtime"; then
		marker=$runtime/runtime.receipt
		if file "$marker" && [ "$(stat -f %u "$marker")" = 0 ] && grep -qx 'microstacks-runtime-v1' "$marker"; then
			installed=yes
		elif [ "$forget" = yes ] || signature "$init" 'github.com/microstacks/init'; then
			installed=yes
		else
			fail "unrecognized runtime directory: $runtime"
		fi
	fi
fi

if [ "$legacy" = yes ]; then
	check=$state
else
	check=$runtime
fi
if exists "$check"; then
	[ -d "$check" ] && [ ! -L "$check" ] || fail "unexpected runtime path: $check"
fi
if [ "$cli$dns$installed$forget" = nononono ] && ! exists "$check" && ! exists "$receipt" &&
	{ [ "$legacy" = yes ] || ! exists "$plist"; }; then
	printf 'No matching Microstacks installation found.\n'
	exit 0
fi

if [ "$dry" = yes ]; then printf 'Dry run: no changes will be made.\n'; fi
if [ "$legacy" = no ]; then startup; fi
if [ "$installed" = yes ] || exists "$check"; then
	stop
	route 192.168.64.3 52:54:00:44:00:01
	if [ "$legacy" = yes ]; then route 192.168.64.4 52:54:00:44:00:02; fi
fi
if [ "$legacy" = no ] && [ "$installed" = yes ]; then untrust_sandbox_ca; fi
if [ "$dns" = yes ] && resolver_matches; then
	remove "$resolver"
elif exists "$resolver"; then
	printf 'Leave unowned or modified resolver %s\n' "$resolver"
fi
if [ "$cli" = yes ]; then remove "$stack"; fi
if [ "$legacy" = yes ] && [ "$installed" = yes ]; then remove "$init"; fi
if [ "$legacy" = yes ] || [ "$installed" = yes ]; then archive "$check"; fi
if [ "$legacy" = no ] && exists "$receipt"; then remove "$receipt"; fi
if [ "$forget" = yes ]; then
	printf 'Forget package receipt %s\n' "$package"
	if [ "$dry" = no ]; then sudo pkgutil --forget "$package"; fi
fi
