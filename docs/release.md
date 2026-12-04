<!-- Copyright 2026 Infranet Technologies, PBC; Author: Ashish Thakwani
SPDX-License-Identifier: BUSL-1.1
Change Date: Four years after first public distribution of this version under BUSL-1.1.
Change License: MPL-2.0 (see LICENSE). -->

# Alpha release

## Linux

Use matching `stack-linux-amd64` or `stack-linux-arm64` release artifacts.
Run `sh install.sh` on a rootful Docker host. The installer can provision Docker
on Ubuntu and Debian, Fedora and RHEL-family systems, openSUSE, Arch, and Alpine
(on a supported package repository). On other distributions, install Docker
Engine 27 or newer first. The runtime needs an eBPF-capable kernel with TCX
support (Linux 6.6 or later upstream). On a non-systemd host, Docker must be
running or managed by OpenRC.

Use rootful [Docker Engine 29.10.1](https://docs.docker.com/engine/release-notes/29/#29101)
or later on Linux, or a supported vendor build with equivalent security fixes.
This applies to the manager and every worker. The installer's Docker Engine 27
check is an API compatibility floor; it does not verify security patches or
upgrade an existing engine. Keep the host kernel and container runtime patched
through their vendor update channels.

The default setup requires active `systemd-resolved`. It registers the
route-only domain `~microstacks.local` on a dedicated link and leaves the system
resolver configuration, default DNS routes, and LAN interfaces alone. The
address of the DNS server is `127.0.6.53:53`; the addresses it returns for
deployments are separate host-local loopback addresses. On hosts with another
DNS manager, use `sh install.sh --external-dns` and have that manager forward
only the Microstacks suffix. To remove the automatic DNS configuration, disable
and stop `microstacks-dns.service`, remove its unit from `/etc/systemd/system`,
and run `systemctl daemon-reload`. Do not change `/etc/resolv.conf`.

The [matrix runner](../tests/linux.sh) exercises release artifacts against a
fresh nested Docker daemon for each distro. It checks install, reinstall,
deployment, host DNS, HTTP through a mounted component, and public DNS with the
Microstacks resolver stopped. Ubuntu exercises real split DNS with
`systemd-resolved` (a fixture invokes the unit commands); other cases use an
externally managed split resolver. The matrix does not test the host init
system at boot, distribution kernels, or every native package installation.

```sh
MICROSTACKS_RELEASE_DIR=/path/to/artifacts sh tests/linux.sh
MICROSTACKS_RELEASE_DIR=/path/to/artifacts sh tests/linux.sh ubuntu-packages
```

## Packaging

Build against an exact Stack revision and prepare a draft before publishing
the Shell release. Tag Stack first. The matching Shell tag builds the CLI
artifacts, installer, and release notes into a draft; the workflow does not
publish it. When building in GitHub Actions, the cross-repository checkout
of private Stack needs a read-only credential. Unauthenticated installers
need a public artifact endpoint; do not expose a private source repository
just to serve release files. The asset endpoint must use HTTPS and serve files
at `<base>/<tag>/<asset>`.

Ship the CLI binaries and matching SHA-256 files in the draft release. Publish
the macOS bundle as an OCI artifact in `microstacks/sandbox` and pin the
manifest digest in `install.sh`. Only Apple Silicon gets a bundled VM in this
alpha. Check the guest's Docker Engine version against
the [Docker Engine security release notes](https://docs.docker.com/engine/release-notes/).
The CLI's minimum supported Docker version is an API compatibility floor, not a
security baseline for the VM.

The installer downloads the OCI manifest and its bundle from Docker Hub over
HTTPS. It shows layer progress, verifies both digests, and starts the Docker VM
directly without Docker Desktop or a Docker client. The VM starts a Swarm manager
named `sandbox`, which appears in the `NODE` column of `stack ps`. The host-only
API is at `127.0.6.7:1983` and the host resolver listens on `192.168.64.1:53`.
It must not install a global DNS override. The installer adds only
`/etc/resolver/microstacks.local`, after verifying both services are ready.
Keep the runtime source out of the public artifact endpoint.

Before publishing the draft or switching the install hostname to it, test
the finished installer and its exact assets on a clean physical Mac or a
macOS environment that supports running the nested Linux VM:

1. Download the installer and binary assets from the draft while signed in.
   Verify their checksums and run the installer with `MICROSTACKS_RELEASE_DIR`
   set to the directory containing those assets.
2. Run it on the clean Mac, with no Docker Desktop or existing Microstacks VM.
3. Check `stack --version`, then `stack ps` with no runtime overrides.
4. Run `MICROSTACKS_E2E_HOST=1 go test ./e2e -run '^TestInstalledRuntimeSmoke$' -count=1`
   from the Shell checkout. It deploys a small stack, verifies HTTP through the
   installed resolver, and removes that deployment.
5. Check normal Internet DNS and rerun the installer to verify that it leaves
   unrelated settings and existing deployments intact.

After publishing, verify that the public installer URL and release assets
can be downloaded without signing in.

Run `sh tests/installer.sh` for the command-level checks. Those checks use a
fixture bundle and mock the running VM and DNS; they are not a VM boot test.

For a local install before uploading the CLI assets, set `MICROSTACKS_RELEASE_DIR`
to the directory containing the binaries and checksums. The macOS installer
still downloads the pinned VM bundle from Docker Hub, so this exercises the
same registry and readiness checks as a public install.

On macOS, the installer selects the CLI for the physical CPU, even when
the invoking terminal runs under Rosetta. To update an existing installation
without restarting the VM or changing DNS, run `sh install.sh --cli-only`
with the same prefix used for installation.

## Uninstall

Run from the Shell checkout as your normal macOS user. The script requests
administrator access only when it needs to change the host.

```sh
sh uninstall.sh --dry-run
sh uninstall.sh
```

Use the same `MICROSTACKS_PREFIX` used for installation, if nondefault. The
installer records which executable and resolver file it owns. If a file has
been replaced or the resolver was already present, the uninstaller leaves it
alone. The uninstaller archives the active runtime directory. For older local
test installs, it also forgets the macOS package receipt.

For the previous per-user install, use `sh uninstall.sh --legacy --dry-run`
and then `sh uninstall.sh --legacy`. This stops the old VMs and edge,
removes recognized legacy binaries, and moves `~/.microstacks` into the
backup directory printed by the script. It checks for known pinned vfkit
guest routes but does not guess at the ownership of other routes or addresses.
It does not uninstall Docker Desktop or remove filesystem Block Stacks.

`--purge` permanently deletes the active runtime state, including VM disks
and their databases and volumes, instead of backing it up. It never deletes
previous backup directories.
