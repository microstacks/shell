#!/bin/sh
# Copyright 2026 Infranet Technologies, PBC
# Author: Ashish Thakwani
# SPDX-License-Identifier: BUSL-1.1
# Change Date: Four years after first public distribution of this version under BUSL-1.1.
# Change License: MPL-2.0 (see LICENSE).

set -eu
root=$(CDPATH= cd -- "$(dirname -- "$0")/.." && pwd)
assets=${MICROSTACKS_RELEASE_DIR:?set MICROSTACKS_RELEASE_DIR to the Linux binaries and checksums}
assets=$(CDPATH= cd -- "$assets" && pwd -P)
platform=${MICROSTACKS_TEST_PLATFORM:-$(docker version --format '{{.Server.Os}}/{{.Server.Arch}}')}
image=${MICROSTACKS_OVERLAY_IMAGE:-}
if [ "$#" -eq 0 ]; then
	set -- ubuntu debian fedora rocky opensuse arch alpine
fi
failures=
for distro do
	target=$platform
	resolved=no
	stage=nested
	wildcard=no
	case "$distro" in
		ubuntu) base=ubuntu:24.04; resolved=yes ;;
		ubuntu-external-dns) base=ubuntu:24.04 ;;
		ubuntu-wsl) base=ubuntu:24.04; wildcard=yes ;;
		ubuntu-packages) base=ubuntu:24.04; resolved=yes; stage=packages ;;
		debian) base=debian:13-slim ;;
		fedora) base=fedora:43 ;;
		rocky) base=rockylinux:9 ;;
		opensuse) base=opensuse/tumbleweed:latest ;;
		arch) base=archlinux:base; target=linux/amd64 ;;
		alpine) base=alpine:3.22 ;;
		*) printf 'Unknown distribution: %s\n' "$distro" >&2; exit 2 ;;
	esac
	tag=microstacks-linux-test:$distro
	printf '\n=== %s (%s) ===\n' "$base" "$target"
	if docker build --platform "$target" --target "$stage" \
		--build-arg DISTRIBUTION="$base" --build-arg RESOLVED="$resolved" \
		-f "$root/tests/linux.Dockerfile" -t "$tag" "$root/tests" &&
		docker run --rm --privileged --platform "$target" \
			-e MICROSTACKS_OVERLAY_IMAGE="$image" \
			-e MICROSTACKS_TEST_DELAY_GWBRIDGE="${MICROSTACKS_TEST_DELAY_GWBRIDGE:-0}" \
			-e MICROSTACKS_TEST_RESOLVED="$resolved" \
			-e MICROSTACKS_TEST_WILDCARD="$wildcard" \
			-e MICROSTACKS_TEST_ENGINE="$stage" \
			-v "$root:/source:ro" -v "$assets:/release:ro" \
			"$tag" sh /source/tests/linux-smoke.sh; then
		printf 'PASS %s\n' "$distro"
	else
		printf 'FAIL %s\n' "$distro" >&2
		failures="$failures $distro"
	fi
done
[ -z "$failures" ] || { printf 'Failed:%s\n' "$failures" >&2; exit 1; }
