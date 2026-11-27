<!-- Copyright 2026 Infranet Technologies, PBC; Author: Ashish Thakwani
SPDX-License-Identifier: BUSL-1.1
Change Date: Four years after first public distribution of this version under BUSL-1.1.
Change License: MPL-2.0 (see LICENSE). -->

# Alpha release

Build against an exact Stack revision and prepare a draft before publishing
the Shell release. When building in GitHub Actions, the cross-repository
checkout of private Stack needs a read-only credential. Unauthenticated
installers need a public artifact endpoint; do not expose a private source
repository just to serve release files. The asset endpoint must use HTTPS
and serve files at `<base>/<tag>/<asset>`.

Ship the four Shell binaries and matching SHA-256 files. The macOS install also
requires `microstacks-runtime-darwin-arm64.pkg` and
`microstacks-runtime-darwin-amd64.pkg`, each with a matching `.sha256`.
Do not publish an install for an architecture whose runtime package has not
been built and verified. The package must provision and start the Docker VM
without Docker Desktop, initialize a Swarm manager, provide the host-only API
at `127.0.6.7:1983`, and start the host resolver on `192.168.64.1:53`.
It must not install a global DNS override. The installer adds only
`/etc/resolver/microstacks.local`, after verifying both services are ready.
Keep the runtime source out of the public artifact endpoint.

Before publishing the draft or switching the install hostname to it, test
the finished installer and its exact assets on a clean physical Mac or a
macOS environment that supports running the nested Linux VM:

1. Download the installer from the candidate HTTPS endpoint without signing in.
2. Run it on the clean Mac, with no Docker Desktop or existing Microstacks VM.
3. Check `stack --version`, then `stack ps` with no runtime overrides.
4. Run `MICROSTACKS_E2E_HOST=1 go test ./e2e -run '^TestInstalledRuntimeSmoke$' -count=1`
   from the Shell checkout. It deploys a small stack, verifies HTTP through the
   installed resolver, and removes that deployment.
5. Check normal Internet DNS and rerun the installer to verify that it leaves
   unrelated settings and existing deployments intact.

Run `sh tests/installer.sh` for the command-level checks. Those checks mock
the runtime package and DNS; they are not a VM boot test.

For a local install using real artifacts before uploading them, set
`MICROSTACKS_RELEASE_DIR` to the directory containing the binaries, runtime
package, and checksums. The installer uses the same verification and readiness
checks as an HTTPS install.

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
alone. For the local alpha test package, the uninstaller also removes the
active runtime directory and forgets its package receipt after moving it aside.

For the previous per-user install, use `sh uninstall.sh --legacy --dry-run`
and then `sh uninstall.sh --legacy`. This stops the old VMs and edge,
removes recognized legacy binaries, and moves `~/.microstacks` into the
backup directory printed by the script. It checks for known pinned vfkit
guest routes but does not guess at the ownership of other routes or addresses.
It does not uninstall Docker Desktop or remove filesystem Block Stacks.

`--purge` permanently deletes the active runtime state, including VM disks
and their databases and volumes, instead of backing it up. It never deletes
previous backup directories.
