#!/bin/sh
# Copyright 2026 Infranet Technologies, PBC
# Author: Ashish Thakwani
# SPDX-License-Identifier: BUSL-1.1
# Change Date: Four years after first public distribution of this version under BUSL-1.1.
# Change License: MPL-2.0 (see LICENSE).

# Runs only inside the disposable matrix container.
set -eu
work=$(mktemp -d)
export MICROSTACKS_TEST_DOCKER_LOG=$work/docker.log
export MICROSTACKS_TEST_BRIDGE_LOG=$work/bridge.log
trap 'result=$?; if [ "$result" != 0 ]; then tail -n 30 "$MICROSTACKS_TEST_DOCKER_LOG" 2>/dev/null || true; cat "$MICROSTACKS_TEST_BRIDGE_LOG" 2>/dev/null || true; docker logs --tail 50 microstacks-host-overlay 2>/dev/null || true; fi' EXIT
export MICROSTACKS_RELEASE_DIR=/release
if [ "${MICROSTACKS_TEST_DELAY_GWBRIDGE:-0}" = 1 ]; then
	[ "${MICROSTACKS_TEST_ENGINE:-nested}" = nested ] && [ -x /release/slowbridge ] || {
		echo 'The delayed gateway test requires the nested daemon and /release/slowbridge.' >&2
		exit 1
	}
fi
if [ "${MICROSTACKS_TEST_ENGINE:-nested}" = nested ]; then
	sh /source/tests/linux-systemctl.sh 'enable' '--now' 'docker.service'
else
	mkdir -p /run/systemd/system
fi

set -- --external-dns
if [ "${MICROSTACKS_TEST_RESOLVED:-no}" = yes ]; then
	mkdir -p /run/dbus /run/systemd/resolve
	chown systemd-resolve:systemd-resolve /run/systemd/resolve
	dbus-daemon --system --fork
	/usr/lib/systemd/systemd-resolved > "$work/resolved.log" 2>&1 &
	attempts=10
	until resolvectl status >/dev/null 2>&1; do
		attempts=$((attempts - 1))
		[ "$attempts" -gt 0 ] || { cat "$work/resolved.log"; exit 1; }
		sleep 1
	done
	resolvectl dns eth0 "$(awk '/^nameserver / {print $2; exit}' /etc/resolv.conf)"
	printf 'nameserver 127.0.0.53\n' > /etc/resolv.conf
	install -m 0755 /source/tests/linux-systemctl.sh /usr/local/bin/systemctl
	set --
fi

if [ "${MICROSTACKS_TEST_DELAY_GWBRIDGE:-0}" = 1 ]; then
	test "$(docker info --format '{{.Swarm.LocalNodeState}}')" = inactive
fi
sh /source/install.sh "$@"
if [ "${MICROSTACKS_TEST_DELAY_GWBRIDGE:-0}" = 1 ]; then
	grep -Fq 'injected missing docker_gwbridge' "$MICROSTACKS_TEST_BRIDGE_LOG"
	grep -Fq 'forwarded docker_gwbridge retry' "$MICROSTACKS_TEST_BRIDGE_LOG"
fi
node=$(docker info --format '{{.Swarm.NodeID}}')
agent=$(docker inspect --format '{{.Id}}' microstacks-host-overlay)
sh /source/install.sh "$@"
test "$node" = "$(docker info --format '{{.Swarm.NodeID}}')"
test "$agent" = "$(docker inspect --format '{{.Id}}' microstacks-host-overlay)"
stack info
if docker volume inspect microstacks-local-tls >/dev/null 2>&1; then
	echo 'A default install should not provision local TLS' >&2
	exit 1
fi
if ss -lntH '( sport = :2375 )' | grep -q .; then
	echo 'An unexpected Docker TCP API is listening on port 2375' >&2
	exit 1
fi
if [ "${MICROSTACKS_TEST_DELAY_GWBRIDGE:-0}" = 1 ]; then
	printf 'Fresh Linux install recovered from a missing Swarm gateway bridge and reinstalled cleanly.\n'
	exit 0
fi

if [ "$#" -gt 0 ] && [ "${MICROSTACKS_TEST_WILDCARD:-no}" != yes ]; then
	# Simulate a site-managed split resolver on systems without resolved.
	upstream=$(awk '/^nameserver / {print $2; exit}' /etc/resolv.conf)
	dnsmasq --bind-interfaces --listen-address=127.0.0.54 --no-resolv --server="$upstream" \
		--server=/microstacks.local/127.0.6.53
	printf 'nameserver 127.0.0.54\n' > /etc/resolv.conf
fi
dig +short +time=2 +tries=2 example.com A | grep -q . || { echo 'Upstream DNS did not answer' >&2; exit 1; }

cd "$work"
stack map caddy:2 smoke -- caddy reverse-proxy --from :80 --to 127.0.0.1:80
stack mount nginx:alpine smoke/
if [ "${MICROSTACKS_TEST_WILDCARD:-no}" = yes ]; then
	stack deploy smoke 0.0.0.0
	host=127.0.0.1
else
	stack deploy smoke
	host=smoke.microstacks.local
fi
attempts=30
until curl --noproxy '*' -fsS --max-time 2 "http://$host/" -o "$work/response" 2> "$work/http.log" &&
	grep -Fq 'Welcome to nginx!' "$work/response"; do
	attempts=$((attempts - 1))
	if [ "$attempts" -le 0 ]; then
		stack ps -r
		cat "$work/http.log"
		for service in $(docker service ls -q); do
			docker service logs --tail 8 "$service" || true
		done
		exit 1
	fi
	sleep 1
done
if [ "$host" != 127.0.0.1 ]; then
	dig +short smoke.microstacks.local A | grep -E '^127\.'
fi
services=$(docker service ls -q | sort)
test -n "$services"
stack_path=$(command -v stack)
docker volume create linux-uninstall-test >/dev/null
sh /source/uninstall.sh --dry-run
test -x "$stack_path"
docker container inspect microstacks-host-overlay >/dev/null
sh /source/uninstall.sh
if [ -e "$stack_path" ] || [ -L "$stack_path" ]; then
	printf 'The Stack CLI was not removed: %s\n' "$stack_path" >&2
	exit 1
fi
if docker container inspect microstacks-host-overlay >/dev/null 2>&1; then
	echo 'The managed host Overlay container was not removed' >&2
	exit 1
fi
test "$services" = "$(docker service ls -q | sort)"
test "$node" = "$(docker info --format '{{.Swarm.NodeID}}')"
docker volume inspect linux-uninstall-test >/dev/null
if [ "${MICROSTACKS_TEST_RESOLVED:-no}" = yes ]; then
	test ! -e /etc/systemd/system/microstacks-dns.service
	if ip link show microstacks-dns >/dev/null 2>&1; then
		echo 'The Microstacks split DNS interface was not removed' >&2
		exit 1
	fi
fi
dig +short +time=2 +tries=2 iana.org A | grep -q .
printf 'Linux install and uninstall smoke passed.\n'
