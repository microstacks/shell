#!/bin/sh
# Copyright 2026 Infranet Technologies, PBC
# Author: Ashish Thakwani
# SPDX-License-Identifier: BUSL-1.1
# Change Date: Four years after first public distribution of this version under BUSL-1.1.
# Change License: MPL-2.0 (see LICENSE).

# Execute the installer's unit against real resolved without systemd as PID 1.
set -eu
unit=/etc/systemd/system/microstacks-dns.service
case "$*" in
	'is-active --quiet systemd-resolved.service') resolvectl status >/dev/null ;;
	'enable --now docker.service')
		socket=/var/run/docker.sock
		if [ "${MICROSTACKS_TEST_DELAY_GWBRIDGE:-0}" = 1 ]; then
			socket=${MICROSTACKS_TEST_DOCKER_LOG%/*}/docker.sock
			/release/slowbridge /var/run/docker.sock "$socket" > "$MICROSTACKS_TEST_BRIDGE_LOG" 2>&1 &
		fi
		dockerd --host="unix://$socket" --storage-driver=vfs \
			--exec-opt native.cgroupdriver=cgroupfs > "$MICROSTACKS_TEST_DOCKER_LOG" 2>&1 &
		attempts=40
		until docker info >/dev/null 2>&1; do
			attempts=$((attempts - 1))
			[ "$attempts" -gt 0 ] || exit 1
			sleep 1
		done
		if [ -f /release/images.tar ]; then
			docker load -i /release/images.tar
		fi
		;;
	daemon-reload) if [ -f "$unit" ]; then systemd-analyze verify "$unit"; fi ;;
	'enable --now microstacks-dns.service')
		if ! ip link show microstacks-dns >/dev/null 2>&1; then
			awk '/^ExecStart=/ {sub(/^ExecStart=/, ""); print}' "$unit" | sh -e
		fi
		;;
	'disable --now microstacks-dns.service')
		awk '/^ExecStopPost=/ {sub(/^ExecStopPost=/, ""); gsub(/\$\$/, "$"); print}' "$unit" | sh -e
		;;
	*) exit 1 ;;
esac
