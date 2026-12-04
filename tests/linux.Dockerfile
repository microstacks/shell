# Copyright 2026 Infranet Technologies, PBC
# Author: Ashish Thakwani
# SPDX-License-Identifier: BUSL-1.1
# Change Date: Four years after first public distribution of this version under BUSL-1.1.
# Change License: MPL-2.0 (see LICENSE).

ARG DISTRIBUTION=alpine:3.22
FROM docker:29-dind AS engine
FROM ${DISTRIBUTION} AS packages
ARG RESOLVED=no
RUN set -eu; \
    if command -v apt-get >/dev/null; then \
        apt-get update; \
        DEBIAN_FRONTEND=noninteractive apt-get install -y --no-install-recommends \
            ca-certificates curl dnsutils dnsmasq-base iproute2 iptables kmod procps; \
        if [ "$RESOLVED" = yes ]; then \
            DEBIAN_FRONTEND=noninteractive apt-get install -y --no-install-recommends dbus systemd-resolved; \
        fi; \
        rm -rf /var/lib/apt/lists/*; \
    elif command -v apk >/dev/null; then \
        apk add --no-cache ca-certificates curl bind-tools dnsmasq iproute2 iptables kmod; \
    elif command -v dnf >/dev/null; then \
        command -v curl >/dev/null || dnf -y install curl; \
        dnf -y install ca-certificates bind-utils dnsmasq iproute iptables-nft kmod procps-ng; \
        dnf clean all; \
    elif command -v pacman >/dev/null; then \
        pacman --disable-sandbox-syscalls -Syu --needed --noconfirm \
            ca-certificates curl bind dnsmasq iproute2 iptables kmod procps-ng; \
    elif command -v zypper >/dev/null; then \
        zypper --non-interactive install ca-certificates curl bind-utils dnsmasq gawk iproute2 iptables kmod procps; \
    fi
FROM packages AS nested
COPY --from=engine /usr/local/bin/ /usr/local/bin/
