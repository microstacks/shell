#!/bin/sh
# Copyright 2026 Infranet Technologies, PBC
# Author: Ashish Thakwani
# SPDX-License-Identifier: BUSL-1.1
# Change Date: Four years after first public distribution of this version under BUSL-1.1.
# Change License: MPL-2.0 (see LICENSE).

set -eu

version=${MICROSTACKS_VERSION:-v0.3.0-alpha}
prefix=${MICROSTACKS_PREFIX:-/usr/local}
repository=${MICROSTACKS_RELEASE_BASE:-https://github.com/microstacks/shell/releases/download}
assets=${MICROSTACKS_RELEASE_DIR:-}
domain=microstacks.local
manager=http://127.0.6.7:1983
resolver=192.168.64.1
runtime=/usr/local/libexec/microstacks-alpha-dev
cli=no
dns=yes
boot=no
temporary=$(mktemp -d "${TMPDIR:-/tmp}/microstacks-install.XXXXXX")
staging=
lock=

cleanup() {
	if [ -n "$staging" ]; then $sudo rm -rf -- "$staging"; fi
	if [ -n "$lock" ]; then $sudo rmdir -- "$lock"; fi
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
		--external-dns) dns=no ;;
		--sandbox-startup) boot=yes ;;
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
	*) fail "MICROSTACKS_VERSION must be an exact version tag" ;;
esac
case "$prefix/" in
	*/../*|*/./*) fail "MICROSTACKS_PREFIX must not contain . or .." ;;
	/*) ;;
	*) fail "MICROSTACKS_PREFIX must be an absolute path" ;;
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
[ "$dns" = yes ] || [ "$system:$cli" = linux:no ] || fail "--external-dns is for Linux runtime installations"
[ "$boot" = no ] || [ "$system:$cli" = darwin:no ] || fail "--sandbox-startup is for macOS runtime installations"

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
	read -r expected rest < "$temporary/$1.sha256" || [ -n "$expected" ] ||
		fail "missing checksum for $1"
	[ "$actual" = "$expected" ] || fail "checksum verification failed for $1"
}

binary() {
	format=$(file -b "$temporary/$asset") || fail "could not inspect $asset"
	case "$architecture:$format" in
		arm64:Mach-O\ 64-bit\ executable\ arm64*|amd64:Mach-O\ 64-bit\ executable\ x86_64*) ;;
		*) fail "$asset does not contain the expected $architecture macOS executable: $format" ;;
	esac
}

registry() {
	printf 'header = "Authorization: Bearer %s"\n' "$token" |
		curl -q -fsSL --proto '=https' --proto-redir '=https' --connect-timeout 15 --retry 2 --config - "$@"
}

manifest() {
	case "$architecture" in
		arm64) pinned=sha256:b5e35edcddbdc5159ab7b6e21ff9e64171df85a3ad1bcd6744972ad4e28bacca ;;
		*) fail "this alpha does not provide a macOS runtime for $architecture" ;;
	esac
	origin=https://registry-1.docker.io/v2/microstacks/sandbox
	token_url='https://auth.docker.io/token?service=registry.docker.io&scope=repository:microstacks/sandbox:pull'
	curl -q -fsSL --proto '=https' --proto-redir '=https' --connect-timeout 15 --retry 2 \
		"$token_url" -o "$temporary/token.json" || fail "could not authenticate the public VM bundle download"
	token=$(plutil -extract token raw -o - "$temporary/token.json") || fail "invalid Docker Hub token response"
	case "$token" in ''|*[!A-Za-z0-9._-]*) fail "invalid Docker Hub token" ;; esac
	file=$temporary/manifest.json
	registry -H 'Accept: application/vnd.oci.image.manifest.v1+json' \
		"$origin/manifests/$pinned" -o "$file" || fail "could not fetch the pinned VM manifest"
	[ "sha256:$(fingerprint "$file")" = "$pinned" ] || fail "VM manifest digest mismatch"
	[ "$(plutil -extract artifactType raw -o - "$file")" = application/vnd.microstacks.sandbox.v1 ] &&
		[ "$(plutil -extract layers.0.mediaType raw -o - "$file")" = application/vnd.microstacks.sandbox.bundle.v1.tar+gzip ] &&
		! plutil -extract layers.1 raw -o - "$file" >/dev/null 2>&1 || fail "invalid VM manifest"
	blob=$(plutil -extract layers.0.digest raw -o - "$file") || fail "missing VM bundle digest"
	case "$blob" in sha256:*) actual=${blob#sha256:} ;; *) fail "invalid VM bundle digest" ;; esac
	case "$actual" in *[!a-f0-9]*) fail "invalid VM bundle digest" ;; esac
	[ "${#actual}" -eq 64 ] || fail "invalid VM bundle digest"
}

unpack() {
	programs='docker docker-cli launch microstacks-init runtime vfkit'
	files='cmdline docker-engine-version images.tar initrd.img kernel kernel-release'
	archive=$temporary/runtime.tar
	contents=$temporary/runtime
	mkdir -p "$contents/bin" "$contents/boot"
	{
		for name in $programs; do printf 'bin/%s\n' "$name"; done
		for name in $files; do printf 'boot/%s\n' "$name"; done
	} | LC_ALL=C sort > "$temporary/expected"
	gzip -dc "$1" > "$archive" || fail "could not decompress the runtime bundle"
	/usr/bin/tar -tf "$archive" > "$temporary/members" || fail "could not read the runtime bundle"
	LC_ALL=C sort "$temporary/members" > "$temporary/actual"
	cmp -s "$temporary/expected" "$temporary/actual" || fail "unexpected files in the runtime bundle"
	while IFS= read -r member; do
		# Stream only known files. Do not materialize archive links or paths.
		/usr/bin/tar -xOf "$archive" "$member" > "$contents/$member" &&
			[ -s "$contents/$member" ] || fail "invalid runtime bundle member: $member"
	done < "$temporary/expected"
}

pull() {
	layer=$(printf '%.12s' "$actual")
	printf 'Pulling from microstacks/sandbox\n%s: Pulling fs layer\n' "$layer"
	set --
	if [ -t 2 ]; then
		set -- --no-silent --progress-bar
	fi
	registry "$@" "$origin/blobs/$blob" -o "$temporary/runtime.tar.gz" || fail "could not download the VM bundle"
	printf '%s: Verifying Checksum\n' "$layer"
	[ "$(fingerprint "$temporary/runtime.tar.gz")" = "$actual" ] || fail "VM bundle digest mismatch"
	printf '%s: Download complete\n' "$layer"
}

reserve() {
	$sudo mkdir "$runtime.lock" || fail "another runtime installation is in progress"
	lock=$runtime.lock
}

startup() {
	label=com.microstacks.sandbox
	service=system/$label
	plist=/Library/LaunchDaemons/$label.plist
	job=$temporary/$label.plist
	cat > "$job" <<'PLIST'
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
	<key>Label</key><string>com.microstacks.sandbox</string>
	<key>RunAtLoad</key><true/>
	<key>KeepAlive</key><true/>
	<key>ThrottleInterval</key><integer>15</integer>
	<key>StandardOutPath</key><string>/var/log/microstacks-sandbox.log</string>
	<key>StandardErrorPath</key><string>/var/log/microstacks-sandbox.log</string>
	<key>ProgramArguments</key>
	<array>
		<string>/bin/sh</string><string>-c</string>
		<string><![CDATA[
set -eu
PATH=/usr/bin:/bin:/usr/sbin:/sbin
export PATH
guest=192.168.64.3
if ! ifconfig lo0 | grep -q 'inet 127\.0\.6\.7 '; then
	ifconfig lo0 inet 127.0.6.7/32 alias
fi
"$1/bin/runtime" stackhub-tunnel --target "$guest:1983" &
relay=$!
trap 'kill "$relay" 2>/dev/null || true' EXIT
trap 'exit 0' HUP INT TERM
# Reuse a running guest on an existing install. At boot, start the VM and edge.
if ! curl --noproxy '*' -fs --max-time 2 "http://$guest:1983/_ping" >/dev/null ||
	[ -z "$(dig +short +time=1 +tries=1 @192.168.64.1 com.microstacks.edge.local. A 2>/dev/null)" ]; then
	"$1/bin/launch"
fi
wait "$relay"
		]]></string>
		<string>microstacks-sandbox</string>
PLIST
	printf '\t\t<string>%s</string>\n\t</array>\n</dict>\n</plist>\n' "$runtime" >> "$job"
	if [ -e "$plist" ] || [ -L "$plist" ]; then
		[ -f "$plist" ] && [ ! -L "$plist" ] && [ "$(stat -f %u "$plist")" = 0 ] &&
			cmp -s "$job" "$plist" || fail "$plist already exists with different settings; leaving it unchanged"
	else
		$sudo install -o root -g wheel -m 0644 "$job" "$plist" || fail "could not install $plist"
	fi
	if ! $sudo launchctl print "$service" >/dev/null 2>&1; then
		$sudo launchctl enable "$service" &&
			$sudo launchctl bootstrap system "$plist" || fail "could not load $service"
	fi
}

bundle() {
	bundle_file=$temporary/runtime.tar.gz
	if [ -n "$assets" ]; then
		bundle_asset=microstacks-runtime-darwin-$architecture.tar.gz
		download "$bundle_asset"
		bundle_file=$temporary/$bundle_asset
	else
		manifest
	fi
	marker=$runtime/runtime.receipt
	if [ -e "$runtime" ] || [ -L "$runtime" ]; then
		[ -d "$runtime" ] && [ ! -L "$runtime" ] && [ "$(stat -f %u "$runtime")" = 0 ] &&
			[ -f "$marker" ] && [ ! -L "$marker" ] && [ "$(stat -f %u "$marker")" = 0 ] &&
			grep -qx 'microstacks-runtime-v1' "$marker" &&
			grep -qx "sha256=$actual" "$marker" ||
			fail "a different runtime is installed; archive it with uninstall.sh first, or use --cli-only"
		reserve
	else
		if curl --noproxy '*' -fs --max-time 2 "$manager/_ping" >/dev/null; then
			fail "a manager is already listening at $manager; stop it before installing the runtime"
		fi
		if [ -z "$assets" ]; then
			pull
		fi
		unpack "$bundle_file"
		printf 'microstacks-runtime-v1\nsha256=%s\n' "$actual" > "$temporary/runtime.receipt"
		$sudo mkdir -p "${runtime%/*}"
		reserve
		[ ! -e "$runtime" ] && [ ! -L "$runtime" ] || fail "the runtime directory appeared during installation"
		staging=$($sudo mktemp -d "$runtime.staging.XXXXXXXX")
		$sudo install -d -o root -g wheel -m 0755 "$staging/bin" "$staging/boot"
		for name in $programs; do
			$sudo install -o root -g wheel -m 0755 "$contents/bin/$name" "$staging/bin/$name"
		done
		for name in $files; do
			mode=0644
			if [ "$name" = images.tar ]; then mode=0600; fi
			$sudo install -o root -g wheel -m "$mode" "$contents/boot/$name" "$staging/boot/$name"
		done
		$sudo install -o root -g wheel -m 0644 "$temporary/runtime.receipt" "$staging/runtime.receipt"
		$sudo chmod 0755 "$staging"
		$sudo mv "$staging" "$runtime"
		staging=
	fi
	printf 'Starting the Microstacks Docker VM...\n'
	startup
	wait_for_runtime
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

keyring() {
	curl -fsSL --proto '=https' --proto-redir '=https' --connect-timeout 15 \
		"https://download.docker.com/linux/$1/gpg" -o "$temporary/docker.asc" || return 1
	mkdir -m 0700 "$temporary/gnupg" || return 1
	gpg --homedir "$temporary/gnupg" --batch --show-keys --with-colons "$temporary/docker.asc" > "$temporary/key" || return 1
	[ "$(awk -F: '$1 == "fpr" {print $10; exit}' "$temporary/key")" = "$2" ] &&
		[ "$(grep -c '^pub:' "$temporary/key")" -eq 1 ] ||
		fail "Docker repository signing key does not match the expected fingerprint"
}

debian() (
	. /etc/os-release
	case "${ID:-}:${UBUNTU_CODENAME:-}" in
		debian:*) family=debian; suite=${VERSION_CODENAME:-} ;;
		*)
			[ "${ID:-}" = ubuntu ] || [ -n "${UBUNTU_CODENAME:-}" ] ||
				fail "configure a trusted Docker Engine package repository for ${ID:-this distribution}"
			family=ubuntu; suite=${UBUNTU_CODENAME:-${VERSION_CODENAME:-}}
			;;
	esac
	case "$suite" in ''|*[!a-z0-9]*) fail "unknown Docker repository suite: $suite" ;; esac
	$sudo env DEBIAN_FRONTEND=noninteractive apt-get install -y --no-install-recommends ca-certificates gnupg || exit 1
	keyring "$family" 9DC858229FC7DD38854AE2D88D81803C0EBFCD88 || exit 1
	cat > "$temporary/docker.sources" <<EOF
Types: deb
URIs: https://download.docker.com/linux/$family
Suites: $suite
Components: stable
Architectures: $architecture
Signed-By: /etc/apt/keyrings/microstacks-docker.asc
EOF
	owned "$temporary/docker.asc" /etc/apt/keyrings/microstacks-docker.asc
	owned "$temporary/docker.sources" /etc/apt/sources.list.d/microstacks-docker.sources
	$sudo apt-get update &&
		$sudo env DEBIAN_FRONTEND=noninteractive apt-get install -y --no-remove --no-install-recommends docker-ce docker-ce-cli
)

rpm() (
	. /etc/os-release
	case "${ID:-}" in
		rhel|rocky|almalinux|ol) family=rhel ;;
		centos) family=centos ;;
		*) fail "configure a trusted Docker Engine package repository for ${ID:-this distribution}" ;;
	esac
	$sudo dnf install -y ca-certificates gnupg2 || exit 1
	keyring "$family" 060A61C51B558A7F742B77AAC52FEB6B621E9F35 || exit 1
	cat > "$temporary/docker.repo" <<EOF
[microstacks-docker]
name=Docker Engine
baseurl=https://download.docker.com/linux/$family/\$releasever/\$basearch/stable
enabled=1
gpgcheck=1
gpgkey=file:///etc/pki/rpm-gpg/MICROSTACKS-DOCKER
EOF
	owned "$temporary/docker.asc" /etc/pki/rpm-gpg/MICROSTACKS-DOCKER
	owned "$temporary/docker.repo" /etc/yum.repos.d/microstacks-docker.repo
	$sudo dnf install -y docker-ce docker-ce-cli
)

owned() {
	if [ -e "$2" ] || [ -L "$2" ]; then
		[ -f "$2" ] && [ ! -L "$2" ] && cmp -s "$1" "$2" ||
			fail "$2 already exists with different settings; leaving it unchanged"
	else
		$sudo mkdir -p "${2%/*}" &&
			$sudo install -o root -g root -m 0644 "$1" "$2" || fail "could not install $2"
	fi
}

packages() {
	command -v dockerd >/dev/null 2>&1 && command -v docker >/dev/null 2>&1 && return
	printf 'Installing Docker Engine from the configured package repositories...\n'
	if command -v apt-get >/dev/null 2>&1; then
		$sudo apt-get update || return 1
		if LC_ALL=C apt-cache policy docker-ce | grep -Eq '^[[:space:]]*Candidate: [0-9]'; then
			$sudo env DEBIAN_FRONTEND=noninteractive apt-get install -y --no-remove --no-install-recommends docker-ce docker-ce-cli
		else
			debian
		fi
	elif command -v apk >/dev/null 2>&1; then
		$sudo apk add docker
	elif command -v dnf >/dev/null 2>&1; then
		if dnf -q list --available docker-ce >/dev/null 2>&1; then
			$sudo dnf install -y docker-ce docker-ce-cli
		elif grep -Eq '^ID="?fedora"?$' /etc/os-release; then
			$sudo dnf install -y moby-engine docker-cli
		else
			rpm
		fi
	elif command -v pacman >/dev/null 2>&1; then
		$sudo pacman -S --needed --noconfirm docker
	elif command -v zypper >/dev/null 2>&1; then
		$sudo zypper --non-interactive install docker
	else
		fail "no supported package manager found; install rootful Docker Engine first, then rerun"
	fi
}

tools() {
	command -v dig >/dev/null 2>&1 && { [ "$dns" = no ] || command -v ip >/dev/null 2>&1; } && return
	if command -v apt-get >/dev/null 2>&1; then
		$sudo apt-get update && $sudo env DEBIAN_FRONTEND=noninteractive apt-get install -y dnsutils iproute2
	elif command -v apk >/dev/null 2>&1; then
		$sudo apk add bind-tools iproute2
	elif command -v dnf >/dev/null 2>&1; then
		$sudo dnf install -y bind-utils iproute
	elif command -v pacman >/dev/null 2>&1; then
		$sudo pacman -S --needed --noconfirm bind iproute2
	elif command -v zypper >/dev/null 2>&1; then
		$sudo zypper --non-interactive install bind-utils iproute2
	else
		fail "install dig and iproute2 using your Linux package manager"
	fi
}

localroot() {
	# Do not inherit a Docker context, remote endpoint, or API override from the shell.
	$sudo env -u DOCKER_HOST -u DOCKER_CONTEXT -u DOCKER_API_VERSION \
		MICROSTACKS_HOST=unix:///var/run/docker.sock "$@"
}

dock() {
	localroot docker --host unix:///var/run/docker.sock "$@"
}

engine() {
	packages || fail "could not install Docker Engine from configured repositories; install Docker Engine 27 or newer and retry"
	if ! dock info >/dev/null 2>&1; then
		if command -v systemctl >/dev/null 2>&1 && [ -d /run/systemd/system ]; then
			$sudo systemctl enable --now docker.service || fail "could not start Docker"
		elif command -v rc-service >/dev/null 2>&1; then
			$sudo rc-update add docker default && $sudo rc-service docker start || fail "could not start Docker"
		else
			fail "start the rootful Docker daemon on /var/run/docker.sock and retry"
		fi
	fi
	server=$(dock version --format '{{.Server.Version}}') || fail "Docker did not answer on its local socket"
	major=${server%%.*}
	case "$major" in
		''|*[!0-9]*) fail "could not determine Docker Engine version: $server" ;;
	esac
	[ "$major" -ge 27 ] || fail "Docker Engine $server is too old; install Docker Engine 27 or newer"
	security=$(dock info --format '{{json .SecurityOptions}}') || fail "could not inspect Docker"
	case "$security" in
		*name=rootless*) fail "this installation requires rootful Docker Engine" ;;
	esac
	state=$(dock info --format '{{.Swarm.LocalNodeState}}/{{.Swarm.ControlAvailable}}') || fail "could not inspect Swarm"
	case "$state" in
		active/true) ;;
		inactive/false)
			printf 'Initializing a local Docker Swarm manager...\n'
			dock swarm init --advertise-addr 127.0.0.1 --listen-addr 127.0.0.1:2377 >/dev/null ||
				fail "could not initialize a single-node Swarm"
			;;
		active/false) fail "the local Docker Engine is a Swarm worker; use its manager instead" ;;
		*) fail "the local Docker Engine is not ready (Swarm state: $state)" ;;
	esac
	localroot "$temporary/$asset" info --prepare ||
		fail "could not start the Microstacks runtime; check Docker and kernel support"
	attempts=30
	while [ "$attempts" -gt 0 ]; do
		if [ "$(dock inspect --format '{{.State.Running}}' microstacks-host-overlay 2>/dev/null || true)" = true ] &&
			[ -n "$(dig +short +time=1 +tries=1 @127.0.6.53 com.microstacks.edge.local. A 2>/dev/null)" ]; then
			return
		fi
		attempts=$((attempts - 1))
		sleep 1
	done
	fail "the Microstacks runtime did not answer DNS at 127.0.6.53:53"
}

resolver() {
	unit=/etc/systemd/system/microstacks-dns.service
	link=microstacks-dns
	ip=$(command -v ip)
	control=$(command -v resolvectl)
	if [ ! -f "$unit" ] && "$ip" link show dev "$link" >/dev/null 2>&1; then
		fail "network interface $link already exists; leaving it unchanged"
	fi
	cat > "$temporary/microstacks-dns.service" <<EOF
# Managed by Microstacks.
[Unit]
Description=Route $domain DNS queries to Microstacks
Requires=systemd-resolved.service
After=systemd-resolved.service
PartOf=systemd-resolved.service

[Service]
Type=oneshot
RemainAfterExit=yes
ExecStart=$ip link add $link type dummy
ExecStart=$ip link set dev $link alias microstacks-dns-managed
ExecStart=$ip address add 192.0.2.53/32 dev $link
ExecStart=$ip link set dev $link up
ExecStart=$control default-route $link no
ExecStart=$control domain $link ~$domain
ExecStart=$control dns $link 127.0.6.53
ExecStopPost=/bin/sh -c 'if [ "\$\$(cat /sys/class/net/$link/ifalias 2>/dev/null)" = microstacks-dns-managed ]; then exec $ip link delete $link; fi'

[Install]
WantedBy=systemd-resolved.service
EOF
	owned "$temporary/microstacks-dns.service" "$unit"
	$sudo systemctl daemon-reload &&
		$sudo systemctl enable --now microstacks-dns.service ||
		fail "could not configure split DNS; check systemctl status microstacks-dns.service"
	"$control" dns "$link" | grep -q '127\.0\.6\.53' ||
		fail "the Microstacks DNS route is not active"
}

if [ "$(id -u)" -eq 0 ]; then
	sudo=
else
	command -v sudo >/dev/null 2>&1 || fail "sudo is required"
	sudo=sudo
fi

if [ "$boot" = yes ]; then
	marker=$runtime/runtime.receipt
	[ -d "$runtime" ] && [ ! -L "$runtime" ] && [ "$(stat -f %u "$runtime")" = 0 ] &&
		[ -f "$marker" ] && [ ! -L "$marker" ] && [ "$(stat -f %u "$marker")" = 0 ] &&
		grep -qx 'microstacks-runtime-v1' "$marker" || fail "no trusted Sandbox installation at $runtime"
	for name in launch runtime; do
		binary=$runtime/bin/$name
		[ -x "$binary" ] && [ -f "$binary" ] && [ ! -L "$binary" ] &&
			[ "$(stat -f %u "$binary")" = 0 ] || fail "untrusted Sandbox executable: $binary"
	done
	reserve
	startup
	wait_for_runtime
	printf 'Sandbox is configured to start automatically on macOS.\n'
	exit 0
fi

asset=stack-${system}-${architecture}
stack=$prefix/bin/stack
download "$asset"
digest=$actual

if [ "$system" = linux ] && { [ -e "$stack" ] || [ -L "$stack" ]; }; then
	[ -f "$stack" ] && [ ! -L "$stack" ] &&
		LC_ALL=C grep -aqF 'github.com/microstacks/shell' "$stack" ||
		fail "$stack is not a Microstacks executable; use a different MICROSTACKS_PREFIX"
fi

if [ "$system:$cli" = linux:no ]; then
	if [ "$dns" = yes ]; then
		command -v resolvectl >/dev/null 2>&1 &&
			command -v systemctl >/dev/null 2>&1 &&
			systemctl is-active --quiet systemd-resolved.service ||
			fail "split DNS requires an active systemd-resolved; use --external-dns for a manually managed resolver"
	fi
	tools || fail "could not install Linux DNS and network utilities"
	chmod 0755 "$temporary/$asset"
	engine
	if [ "$dns" = yes ]; then
		resolver
	fi
fi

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
		resolver_file=/etc/resolver/$domain
		printf 'nameserver %s\nport 53\n' "$resolver" > "$temporary/resolver"
		if [ -L "$resolver_file" ] || { [ -e "$resolver_file" ] && ! cmp -s "$temporary/resolver" "$resolver_file"; }; then
			fail "$resolver_file already exists with different settings; leaving it unchanged"
		fi
		bundle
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

if [ "$cli" = no ] || [ "$system" = linux ]; then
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
elif [ "$cli" = yes ]; then
	printf '\nMicrostacks CLI installed. Use an existing Docker Swarm manager, then run stack ps.\n'
else
	printf '\nMicrostacks runtime is ready. Run stack info, then deploy a Block Stack with stack deploy STACK.\n'
	if [ "$dns" = no ]; then
		printf 'Route %s to 127.0.6.53:53 using your local resolver.\n' "$domain"
	fi
	if [ "$(id -u)" -ne 0 ] && ! docker --host unix:///var/run/docker.sock info >/dev/null 2>&1; then
		printf 'Your user cannot access the Docker socket. Use sudo for stack runtime commands or configure Docker access explicitly.\n'
	fi
fi
