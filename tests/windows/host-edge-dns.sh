#!/bin/sh
# Copyright 2026 Infranet Technologies, PBC
# SPDX-License-Identifier: BUSL-1.1

set -eu

fail() { printf '%s\n' "$*" >&2; exit 1; }

case $(uname -r | tr '[:upper:]' '[:lower:]') in
    *microsoft*wsl2*|*wsl2*microsoft*) ;;
    *) fail 'Run this test inside Ubuntu on the stock WSL 2 kernel' ;;
esac

routes=$(ip -4 route show table main default dev eth0)
gateway=$(printf '%s\n' "$routes" | awk '
    $1 == "default" && $2 == "via" {
        metric = 0
        for (i = 3; i < NF; i++) if ($i == "metric") metric = $(i + 1)
        if (address == "" || metric < lowest) { address = $3; lowest = metric }
    }
    END { print address }
')
[ -n "$gateway" ] || fail 'No default IPv4 gateway on eth0; use WSL NAT mode'

dock() { docker --host unix:///var/run/docker.sock "$@"; }
bridge=$(dock network inspect docker_gwbridge --format '{{range .IPAM.Config}}{{println .Gateway}}{{end}}')
manager=$(printf '%s\n' "$bridge" | awk '
    /^[0-9]+\.[0-9]+\.[0-9]+\.[0-9]+$/ { address = $0; count++ }
    END { if (count == 1) print address }
')
[ -n "$manager" ] && [ "$manager" != "$gateway" ] ||
    fail 'Could not identify a Docker gateway bridge address distinct from the WSL gateway'

name=host.edge.microstacks.local
if ! reply=$(dock run --rm --dns "$manager" alpine:3.22 nslookup -type=A "$name"); then
    printf '%s\n' "$reply" >&2
    fail "The test container could not resolve $name through Overlay at $manager"
fi
answer=$(printf '%s\n' "$reply" | awk '
    /^Name:[[:space:]]/ { answer = 1 }
    answer && /^Address( [0-9]+)?:[[:space:]]/ { print $NF }
')
[ "$answer" = "$gateway" ] ||
    fail "Expected $name to resolve only to WSL gateway $gateway; got ${answer:-no address}"
printf 'PASS: Container resolved %s to the WSL gateway %s.\n' "$name" "$gateway"
