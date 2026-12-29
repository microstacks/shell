#!/bin/sh
# Copyright 2026 Infranet Technologies, PBC
# SPDX-License-Identifier: BUSL-1.1

set -eu
root=$(CDPATH= cd -- "$(dirname -- "$0")/.." && pwd)
work=$(mktemp -d)
trap 'status=$?; if [ "$status" -ne 0 ] && [ -f "$work/output" ]; then cat "$work/output" >&2; fi; rm -rf "$work"; exit "$status"' EXIT
export work
export MICROSTACKS_PREFIX=$work/prefix
export DOCKER_HOST=tcp://unexpected.invalid:2375 DOCKER_CONTEXT=unexpected DOCKER_API_VERSION=1.23
mkdir -p "$work/bin" "$MICROSTACKS_PREFIX/bin"
sed -e "s|/etc/systemd/system/microstacks-dns.service|$work/unit|g" \
	-e "s|/var/run/docker.sock|$work/docker.sock|g" -e 's/\[ -S "$socket" \]/[ -f "$socket" ]/g' \
	"$root/uninstall.sh" > "$work/uninstall.sh"
stack=$MICROSTACKS_PREFIX/bin/stack
fixture_agent=$(printf '%064d' 1)
export fixture_agent

cat > "$work/bin/stub" <<'SCRIPT'
#!/bin/sh
set -eu
case "${0##*/}" in
	uname) printf 'Linux\n' ;;
	id|stat) printf '0\n' ;;
	sudo) exit 70 ;;
	systemctl)
		case "$*" in
			'disable --now microstacks-dns.service'|'daemon-reload') printf '%s\n' "$*" >> "$work/events" ;;
			*) exit 71 ;;
		esac ;;
	docker)
		test -z "${DOCKER_HOST:-}${DOCKER_CONTEXT:-}${DOCKER_API_VERSION:-}"
		test "$1" = --host
		test "$2" = "unix://$work/docker.sock"
		shift 2
		case "$*" in
			'container ls --all --no-trunc --filter name=^/microstacks-host-overlay$ --filter label=com.microstacks.managed=true --format {{.ID}}')
				test ! -f "$work/docker-error" || exit 72
				if [ -f "$work/agent" ]; then printf '%s\n' "$fixture_agent"; fi ;;
			"container stop $fixture_agent") test -f "$work/agent"; printf 'stop-overlay\n' >> "$work/events" ;;
			"container rm $fixture_agent") rm "$work/agent"; printf 'remove-overlay\n' >> "$work/events" ;;
			*) exit 73 ;;
		esac ;;
esac
SCRIPT
chmod +x "$work/bin/stub"
for command in uname id stat sudo systemctl docker; do ln -s stub "$work/bin/$command"; done
export PATH=$work/bin:$PATH

run() { sh "$work/uninstall.sh" "$@" > "$work/output"; }
cli() { printf 'github.com/microstacks/shell/deploy\n' > "$stack"; }
present() { for path do test -f "$path"; done; }
absent() { for path do test ! -e "$path"; done; }
cli
cat > "$work/unit" <<'UNIT'
# Managed by Microstacks.
ExecStart=/usr/sbin/ip link set dev microstacks-dns alias microstacks-dns-managed
ExecStart=/usr/bin/resolvectl dns microstacks-dns 127.0.6.53
UNIT
touch "$work/docker.sock" "$work/agent" "$work/volume"
run --dry-run
grep -q '^Remove managed host Overlay container$' "$work/output"
present "$stack" "$work/unit" "$work/agent"
absent "$work/events"

touch "$work/docker-error"
if run 2> "$work/error"; then exit 1; fi
grep -q 'could not inspect local Docker' "$work/error"
present "$stack" "$work/unit" "$work/agent"
absent "$work/events"
rm "$work/docker-error"

run
printf 'disable --now microstacks-dns.service\ndaemon-reload\nstop-overlay\nremove-overlay\n' | cmp -s - "$work/events"
absent "$stack" "$work/unit" "$work/agent"
present "$work/volume"
run
grep -q '^No matching Microstacks installation found\.$' "$work/output"

rm "$work/events"
printf 'unrelated CLI\n' > "$stack"
printf 'external DNS configuration\n' > "$work/unit"
run
present "$stack" "$work/unit"
absent "$work/events"

cli
touch "$work/agent" "$work/docker-error"
run --cli-only
absent "$stack" "$work/events"
present "$work/agent" "$work/unit"
printf 'Linux uninstaller fixtures passed.\n'
