#!/bin/sh
# Copyright 2026 Infranet Technologies, PBC
# Author: Ashish Thakwani
# SPDX-License-Identifier: BUSL-1.1
# Change Date: Four years after first public distribution of this version under BUSL-1.1.
# Change License: MPL-2.0 (see LICENSE).

set -eu
root=$(CDPATH= cd -- "$(dirname -- "$0")/.." && pwd)
default_release=$(sed -n 's/^[[:space:]]*Version = "\([^"]*\)"$/v\1/p' "$root/version/version.go")
test -n "$default_release"
work=$(mktemp -d)
trap 'status=$?; if [ "$status" -ne 0 ] && [ -f "$work/output" ]; then cat "$work/output" >&2; cat "$work/events" >&2; fi; rm -rf "$work"; exit "$status"' EXIT
export default_release work
mkdir -p "$work/bin" "$work/assets" "$work/resolver" "$work/LaunchDaemons"

# Redirect macOS system paths into this disposable fixture.
sed -e "s|/usr/local/libexec/microstacks-alpha-dev|$work/runtime|g" \
	-e "s|/etc/resolver|$work/resolver|g" -e "s|/Library/LaunchDaemons|$work/LaunchDaemons|g" \
	-e 's|/usr/bin/security|security|g' \
	"$root/install.sh" > "$work/install.sh"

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
	stat)
		case "$2" in
			%u:%Lp) if [ -d "$3" ]; then printf '0:700\n'; else printf '0:600\n'; fi ;;
			*) printf '0\n' ;;
		esac ;;
	id) printf '%s\n' 12345 ;;
	sudo)
		if [ "$1" = -v ]; then
			printf 'Password:\n' >&2
			[ "${fixture_sudo_denied:-no}" = no ]
		else
			exec "$@"
		fi ;;
	security)
		case "$1" in
			find-certificate) test -f "$work/trusted-ca" && cat "$work/trusted-ca" ;;
			verify-cert)
				test "$2 $3 $4 $5 $6 $7 $8 $9 ${10}" = '-q -L -p ssl -k /Library/Keychains/System.keychain -n sandbox-check.microstacks.local -c'
				test "${11}" = "$work/runtime/local-ca/wildcard.crt"
				test -f "$work/approved-ca" ;;
			add-trusted-cert)
				test "$2 $3 $4 $5 $6 $7 $8" = '-d -r trustRoot -p ssl -k /Library/Keychains/System.keychain'
				test "$9" = "$work/runtime/local-ca/root.crt"
				printf 'fixture: Keychain authorization\n' >&2
				printf 'SHA-256 hash: %s\n' "$(sed -n 's/^sha256=//p' "$work/runtime/local-ca.receipt")" > "$work/trusted-ca"
				if [ "${fixture_keychain_interrupted:-no}" = yes ]; then
					kill -INT "$PPID"
					exit 130
				fi
				if [ "${fixture_keychain_denied:-no}" = yes ]; then
					printf 'SecTrustSettingsSetTrustSettings: The authorization was canceled by the user.\n' >&2
					exit 1
				fi
				: > "$work/approved-ca"
				printf 'trust-local-ca\n' >> "$work/events" ;;
			*) exit 1 ;;
		esac ;;
	launchctl)
		case "$1" in
			print) test -f "$work/loaded" && test -f "$work/runtime/runtime.receipt" ;;
			enable) test "$2" = system/com.microstacks.sandbox ;;
			bootstrap)
				test "$2" = system
				test "$3" = "$work/LaunchDaemons/com.microstacks.sandbox.plist"
				test -x "$work/runtime/bin/launch"
				grep -q '<key>RunAtLoad</key><true/>' "$3"
				grep -q '<key>KeepAlive</key><true/>' "$3"
				grep -Fxq 'relay_command=relay' "$3"
				grep -Fq 'relay_command=stackhub-tunnel' "$3"
				grep -Fq '"$1/bin/runtime" "$relay_command" --target "$guest:1983" &' "$3"
				printf 'launch\n' >> "$work/events"
				: > "$work/loaded" ;;
			*) exit 1 ;;
		esac ;;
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
			http://127.0.6.7:1983/_ping) test "${fixture_busy:-no}" = yes ;;
			https://auth.docker.io/token\?*)
				printf 'token\n' >> "$work/registry"
				printf '{"token":"fixture.token"}\n' > "$destination" ;;
			https://registry-1.docker.io/v2/microstacks/sandbox/manifests/*)
				IFS= read -r auth
				test "$auth" = 'header = "Authorization: Bearer fixture.token"'
				test "${url##*/}" = "sha256:$(cat "$work/pinned")"
				printf 'manifest\n' >> "$work/registry"
				cp "$work/manifest.json" "$destination" ;;
			https://registry-1.docker.io/v2/microstacks/sandbox/blobs/*)
				IFS= read -r auth
				test "$auth" = 'header = "Authorization: Bearer fixture.token"'
				printf 'blob\n' >> "$work/registry"
				test "${fixture_download_error:-no}" = no
				cp "$work/assets/microstacks-runtime-darwin-arm64.tar.gz" "$destination" ;;
			"https://fixture.example/releases/${fixture_release:-$default_release}/"*)
				cp "$work/assets/${url##*/}" "$destination" ;;
			*) exit 1 ;;
		esac ;;
	plutil)
		case "$2" in
			Swarm.ControlAvailable) printf 'true\n' ;;
			token) printf 'fixture.token\n' ;;
			artifactType) printf 'application/vnd.microstacks.sandbox.v1\n' ;;
			layers.0.mediaType) printf 'application/vnd.microstacks.sandbox.bundle.v1.tar+gzip\n' ;;
			layers.0.digest) sed -n 's/^.*"digest":"\([^"]*\)".*$/\1/p' "$6" ;;
			*) exit 1 ;;
		esac ;;
	dig)
		printf 'dns\n' >> "$work/events"
		printf '192.168.64.1\n' ;;
	install)
		if [ "$1" = -d ]; then shift 7; mkdir -p "$@"; exit; fi
		case "$8" in
			"$work/runtime.staging."*|"$work/LaunchDaemons/"*) ;;
			*) printf '%s\n' "install:${7##*/}" >> "$work/events" ;;
		esac
		cp "$7" "$8"
		chmod "$6" "$8" ;;
	sleep) : ;;
	*) exit 1 ;;
esac
SCRIPT
chmod +x "$work/bin/stub"
for command in uname sysctl file stat id sudo curl plutil dig install sleep launchctl security; do
	ln -s stub "$work/bin/$command"
done

checksum() {
	asset=$1
	if command -v shasum >/dev/null 2>&1; then
		shasum -a 256 "$work/assets/$asset" > "$work/assets/$asset.sha256"
	else
		sha256sum "$work/assets/$asset" > "$work/assets/$asset.sha256"
	fi
}

for asset in stack-darwin-arm64 stack-linux-arm64; do
	printf 'fixture: github.com/microstacks/shell %s\n' "$asset" > "$work/assets/$asset"
	checksum "$asset"
done

bundle=microstacks-runtime-darwin-arm64.tar.gz
mkdir -p "$work/payload/bin" "$work/payload/boot"
for member in bin/docker bin/docker-cli bin/microstacks-init bin/runtime bin/vfkit \
	boot/cmdline boot/docker-engine-version boot/images.tar boot/initrd.img boot/kernel boot/kernel-release; do
	printf 'fixture: %s\n' "$member" > "$work/payload/$member"
done
cat > "$work/payload/bin/launch" <<'SCRIPT'
#!/bin/sh
set -eu
printf 'launch\n' >> "$work/events"
SCRIPT
cat > "$work/payload/bin/docker" <<'SCRIPT'
#!/bin/sh
set -eu
test "$1 $2" = '-H tcp://127.0.6.7:1983'
shift 2
case "$1" in
	image)
		test "$2 $3 $4 $5" = 'inspect --format {{.Id}} microstacks/init:latest'
		test -f "$work/guest-helper-loads"
		printf '%s\n' 'sha256:6c89459053bc571605a92457dc374e4b472f5dfaeb630142c3a44dd69334c749' ;;
	load)
		test "$2 $3 $4" = "--quiet --input $work/runtime/boot/images.tar"
		test -s "$4"
		printf 'load\n' >> "$work/guest-helper-loads" ;;
	run)
		test -f "$work/guest-helper-loads"
		case "$*" in
			*'--network none '*',source=microstacks-local-tls,target=/tls,volume-nocopy '*'/bin/sh sha256:'*' -ec '*)
				mkdir -p "$work/guest-tls" ;;
			*) exit 1 ;;
		esac
		for script do :; done
		# The mock runs container scripts with the macOS mv, which lacks -T.
		script=$(printf '%s' "$script" | sed \
			-e "s|destination=/tls$|destination=$work/guest-tls|" \
			-e 's|mv -fT |mv -f |g' -e 's|mv -T |mv |g')
		exec /bin/sh -ec "$script" ;;
	*) exit 1 ;;
esac
SCRIPT

pack() {
	tar -czf "$work/assets/$bundle" -C "$work/payload" \
		bin/docker bin/docker-cli bin/launch bin/microstacks-init bin/runtime bin/vfkit \
		boot/cmdline boot/docker-engine-version boot/images.tar boot/initrd.img boot/kernel boot/kernel-release "$@"
	checksum "$bundle"
	printf '{"layers":[{"digest":"sha256:%s"}]}\n' "$(awk '{print $1}' "$work/assets/$bundle.sha256")" > "$work/manifest.json"
	if command -v shasum >/dev/null 2>&1; then
		shasum -a 256 "$work/manifest.json" | awk '{print $1}' > "$work/pinned"
	else
		sha256sum "$work/manifest.json" | awk '{print $1}' > "$work/pinned"
	fi
}
pack

run() (
	fixture_system=$1 fixture_ready=$2
	shift 2
	export fixture_system fixture_ready
	unset MICROSTACKS_VERSION
	sed "s/pinned=sha256:[a-f0-9]*/pinned=sha256:$(cat "$work/pinned")/" "$work/install.sh" > "$work/fixture-install.sh"
	PATH="$work/bin:$PATH" \
		MICROSTACKS_VERSION=${fixture_release:-} \
		MICROSTACKS_PREFIX="$work/prefix" \
		MICROSTACKS_RELEASE_DIR=${fixture_assets:-} \
		MICROSTACKS_RELEASE_BASE=https://fixture.example/releases \
		sh "$work/fixture-install.sh" "$@" > "$work/output" 2>&1
)

(run Linux yes --cli-only)
test "$(cat "$work/events")" = 'install:stack-linux-arm64'
test ! -e "$work/resolver/microstacks.local"
test ! -e "$work/trusted-ca"

: > "$work/events"
(fixture_release=v0.1.0-alpha.1 run Linux yes --cli-only)
test "$(cat "$work/events")" = 'install:stack-linux-arm64'

: > "$work/events"
(fixture_assets="$work/assets" run Linux yes --cli-only)
test "$(cat "$work/events")" = 'install:stack-linux-arm64'

: > "$work/events"
if (fixture_sudo_denied=yes run Darwin yes); then
	echo 'installer continued without administrator approval' >&2
	exit 1
fi
grep -Fq 'administrator access was not granted; no changes were made' "$work/output"
test ! -e "$work/runtime" && test ! -s "$work/events"
test ! -s "$work/registry"
if grep -Fq 'Verifying stack-darwin-arm64' "$work/output"; then exit 1; fi
: > "$work/registry"
mkdir "$work/cli-assets"
cp "$work/assets/stack-darwin-arm64" "$work/assets/stack-darwin-arm64.sha256" "$work/cli-assets/"
(fixture_machine=x86_64 fixture_assets="$work/cli-assets" run Darwin yes)
test "$(grep -E '^Administrator access|^Password:$|^Verifying stack-darwin-arm64|^Pulling from microstacks/sandbox$|^Starting the Microstacks' "$work/output")" = 'Administrator access is required to set up and run the Microstacks Sandbox. Press Ctrl+C to cancel.
Password:
Verifying stack-darwin-arm64...
Pulling from microstacks/sandbox
Starting the Microstacks Sandbox...'
if grep -Fq 'Verifying microstacks-runtime-' "$work/output"; then exit 1; fi
layer=$(cut -c 1-12 "$work/assets/$bundle.sha256")
test "$(grep -F -e 'Pulling from microstacks/sandbox' -e "$layer: " "$work/output")" = "Pulling from microstacks/sandbox
$layer: Pulling fs layer
$layer: Verifying Checksum
$layer: Download complete"
test "$(cat "$work/events")" = 'launch
manager
dns
install:resolver
install:stack-darwin-arm64
install:install.receipt'
test "$(cat "$work/resolver/microstacks.local")" = 'nameserver 192.168.64.1
port 53'
grep -qx 'resolver=managed' "$work/prefix/share/microstacks/install.receipt"
grep -qx 'microstacks-runtime-v1' "$work/runtime/runtime.receipt"
test "$(cat "$work/registry")" = 'token
manifest
blob'
test ! -e "$work/runtime/local-ca" && test ! -e "$work/trusted-ca"
test ! -e "$work/guest-tls/local" && test ! -e "$work/runtime/local-ca.receipt"
test ! -e "$work/guest-helper-loads"
if grep -Fq 'Trust the self-signed Sandbox root certificate' "$work/output"; then exit 1; fi

for result in denied interrupted; do
	: > "$work/events"
	if [ "$result" = denied ]; then
		(fixture_keychain_denied=yes run Darwin yes --with-local-ca)
		test "$(grep -E '^(SecTrustSettingsSetTrustSettings:|Warning:)' "$work/output")" = 'SecTrustSettingsSetTrustSettings: The authorization was canceled by the user.
Warning: Stacks that require HTTPS will not work.'
	else
		(fixture_keychain_interrupted=yes run Darwin yes --with-local-ca)
	fi
	grep -Fxq 'Warning: Stacks that require HTTPS will not work.' "$work/output"
	grep -Fq 'Microstacks is ready.' "$work/output"
	cmp "$work/assets/stack-darwin-arm64" "$work/prefix/bin/stack"
	test -f "$work/trusted-ca" && test ! -e "$work/approved-ca"
	test -f "$work/runtime/local-ca.receipt"
done

: > "$work/events"
: > "$work/registry"
run Darwin yes --with-local-ca
if grep -Fq 'Warning: Stacks that require HTTPS' "$work/output"; then exit 1; fi
if grep -Fq 'Use --without-local-ca' "$work/output"; then exit 1; fi
test "$(grep -E '^(Administrator access|Enter your administrator password|Password:)' "$work/output")" = 'Administrator access is required to set up and run the Microstacks Sandbox. Press Ctrl+C to cancel.
Password:'
test "$(grep -E '^(Trust the self-signed Sandbox root certificate|Please enter your password|fixture: Keychain authorization)' "$work/output")" = 'Trust the self-signed Sandbox root certificate to enable local HTTPS.
Please enter your password when prompted.
fixture: Keychain authorization'
test "$(cat "$work/events")" = 'manager
dns
install:local-ca.receipt
trust-local-ca
install:stack-darwin-arm64
install:install.receipt'
grep -qx 'resolver=managed' "$work/prefix/share/microstacks/install.receipt"
test "$(cat "$work/registry")" = 'token
manifest'
ca=$work/runtime/local-ca
test -f "$ca/root.key" && test -f "$ca/wildcard.key"
test "$(cat "$work/guest-helper-loads")" = load
tls=$work/guest-tls/local
test "$(ls -A "$tls")" = 'Caddyfile
wildcard.crt
wildcard.key'
cmp "$ca/wildcard.crt" "$tls/wildcard.crt"
cmp "$ca/wildcard.key" "$tls/wildcard.key"
test "$(ls -l "$tls/wildcard.key" | cut -c 1-10)" = -rw-------
grep -Fq 'tls /run/microstacks/tls/local/wildcard.crt /run/microstacks/tls/local/wildcard.key' "$tls/Caddyfile"
test "$(ls -ld "$ca" | cut -c 1-10)" = drwx------
test "$(ls -l "$ca/root.key" | cut -c 1-10)" = -rw-------
test "$(ls -l "$ca/wildcard.key" | cut -c 1-10)" = -rw-------
/usr/bin/openssl verify -CAfile "$ca/root.crt" -purpose sslserver "$ca/wildcard.crt"
/usr/bin/openssl x509 -in "$ca/wildcard.crt" -noout -text | grep -Eq '^[[:space:]]+DNS:\*\.microstacks\.local[[:space:]]*$'
if openssl verify -help 2>&1 | grep -q -- '-verify_hostname'; then
	for name in damail.microstacks.local inbox.microstacks.local; do
		openssl verify -CAfile "$ca/root.crt" -purpose sslserver -verify_hostname "$name" "$ca/wildcard.crt"
	done
	if openssl verify -CAfile "$ca/root.crt" -verify_hostname damail.example.com "$ca/wildcard.crt" >/dev/null 2>&1; then
		echo 'local certificate matched an unrelated hostname' >&2
		exit 1
	fi
fi
cp "$ca/wildcard.crt" "$work/first-wildcard.crt"
cp "$tls/wildcard.key" "$work/first-wildcard.key"
cp "$tls/Caddyfile" "$work/first-Caddyfile"
cp "$work/runtime/local-ca.receipt" "$work/first-ca.receipt"
: > "$work/events"
# Reinstall over a TLS volume from the installer that used the Overlay certificate.
sed 's|/run/microstacks/tls/local/wildcard\.crt|/overlay/microstacks-local.crt|' "$work/first-Caddyfile" > "$tls/Caddyfile"
rm "$tls/wildcard.crt"
run Darwin yes --with-local-ca
cmp -s "$ca/wildcard.crt" "$work/first-wildcard.crt"
cmp -s "$work/first-wildcard.crt" "$tls/wildcard.crt"
cmp -s "$work/first-wildcard.key" "$tls/wildcard.key"
cmp -s "$work/first-Caddyfile" "$tls/Caddyfile"
cmp -s "$work/runtime/local-ca.receipt" "$work/first-ca.receipt"
if grep -q 'trust-local-ca' "$work/events"; then exit 1; fi
if grep -Fq 'Trust the self-signed Sandbox root certificate' "$work/output"; then exit 1; fi
test "$(cat "$work/guest-helper-loads")" = load

: > "$work/events"
run Darwin yes
cmp -s "$work/first-ca.receipt" "$work/runtime/local-ca.receipt"
cmp -s "$work/first-wildcard.crt" "$tls/wildcard.crt"
cmp -s "$work/first-wildcard.key" "$tls/wildcard.key"
cmp -s "$work/first-Caddyfile" "$tls/Caddyfile"
if grep -Eq 'trust-local-ca|install:local-ca.receipt' "$work/events"; then exit 1; fi
if grep -Fq 'Trust the self-signed Sandbox root certificate' "$work/output"; then exit 1; fi

: > "$work/events"
: > "$work/registry"
rm "$work/loaded"
run Darwin yes --sandbox-startup
test "$(cat "$work/events")" = 'launch
manager
dns'
test ! -s "$work/registry"
grep -q 'configured to start automatically' "$work/output"

: > "$work/events"
cp "$work/LaunchDaemons/com.microstacks.sandbox.plist" "$work/owned.plist"
printf 'unowned startup job\n' > "$work/LaunchDaemons/com.microstacks.sandbox.plist"
if run Darwin yes --sandbox-startup; then
	echo 'installer replaced an unowned startup job' >&2
	exit 1
fi
test ! -s "$work/events"
mv "$work/owned.plist" "$work/LaunchDaemons/com.microstacks.sandbox.plist"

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
printf 'microstacks-runtime-v1\nsha256=different\n' > "$work/runtime/runtime.receipt"
if run Darwin yes; then
	echo 'installer replaced a different runtime bundle' >&2
	exit 1
fi
test ! -s "$work/events"
grep -q 'a different runtime is installed' "$work/output"
rm -rf "$work/runtime"

: > "$work/events"
if run Darwin no; then
	echo "installer reported success without a ready manager" >&2
	exit 1
fi
test ! -e "$work/resolver/microstacks.local"
grep -q 'did not become ready' "$work/output"

: > "$work/events"
rm -rf "$work/runtime"
if (fixture_busy=yes run Darwin yes); then
	echo 'installer replaced a live manager without a runtime receipt' >&2
	exit 1
fi
test ! -e "$work/runtime" && test ! -s "$work/events"
grep -q 'a manager is already listening' "$work/output"

: > "$work/events"
if (fixture_download_error=yes run Darwin yes); then
	echo 'installer reported success after a failed layer download' >&2
	exit 1
fi
test ! -e "$work/runtime" && test ! -s "$work/events"
grep -q 'could not download the VM bundle' "$work/output"
if grep -q 'Download complete' "$work/output"; then exit 1; fi

: > "$work/events"
printf 'unexpected file\n' > "$work/payload/boot/extra"
pack boot/extra
if run Darwin yes; then
	echo 'installer accepted an unexpected bundle member' >&2
	exit 1
fi
test ! -e "$work/runtime" && test ! -s "$work/events"
grep -q 'unexpected files in the runtime bundle' "$work/output"

mv "$work/payload/boot/kernel" "$work/kernel"
ln -s "$work/kernel" "$work/payload/boot/kernel"
pack
if run Darwin yes; then
	echo 'installer accepted an archive link as a runtime file' >&2
	exit 1
fi
test ! -e "$work/runtime" && test ! -s "$work/events"
grep -q 'invalid runtime bundle member: boot/kernel' "$work/output"
rm "$work/payload/boot/kernel"
mv "$work/kernel" "$work/payload/boot/kernel"
pack

: > "$work/events"
printf 'changed after hashing\n' >> "$work/manifest.json"
if run Darwin yes; then
	echo "installer accepted an invalid registry manifest digest" >&2
	exit 1
fi
test ! -s "$work/events"
grep -q 'VM manifest digest mismatch' "$work/output"
pack

: > "$work/events"
printf 'changed after hashing\n' >> "$work/assets/$bundle"
if run Darwin yes; then
	echo "installer accepted an invalid checksum" >&2
	exit 1
fi
test ! -s "$work/events"
grep -q 'VM bundle digest mismatch' "$work/output"
if grep -q 'Download complete' "$work/output"; then exit 1; fi

pack
: > "$work/events"
: > "$work/registry"
rm -f "$work/loaded" "$work/LaunchDaemons/com.microstacks.sandbox.plist"
rm -rf "$work/guest-tls"
(fixture_assets="$work/assets" run Darwin yes)
test ! -s "$work/registry"
test -x "$work/runtime/bin/launch"
grep -qx "sha256=$(awk '{print $1}' "$work/assets/$bundle.sha256")" "$work/runtime/runtime.receipt"
printf 'Installer fixtures passed (digest-pinned registry download, local bundle, VM launch, reinstall, conflicts, architecture, CLI-only update, readiness, and archive contents).\n'
