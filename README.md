<!-- Copyright 2026 Infranet Technologies, PBC; Author: Ashish Thakwani
SPDX-License-Identifier: BUSL-1.1
Change Date: Four years after first public distribution of this version under BUSL-1.1.
Change License: MPL-2.0 (see LICENSE). -->

# Microstacks CLI

`stack` builds hierarchical Block Stacks on the filesystem and deploys them as
Vector Maps on Docker Swarm. Dependencies use stable loopback endpoints, so
the application describes its topology without Docker addresses or a service
registry.

This is an alpha release for evaluation. It supports single-node and
multi-node Docker Swarms on a trusted network. The Microstacks Docker VM on
macOS remains the default local runtime. Kubernetes, cross-cloud binding, NAT
traversal, and service mobility are not part of this release.

## Requirements

- Docker Engine 27 or newer
- a Docker Swarm manager
- a reachable Docker API on each worker selected by `stack snap`
- Go 1.26 or newer when building from source

On Apple Silicon Macs, the installer fetches the VM bundle from Docker Hub by
digest, starts the Docker VM, and configures the `microstacks.local` resolver.
No existing Docker installation is required. Linux runs directly on the host
with rootful Docker Engine; it does not require a VM.

On Linux, use Docker Engine 29.10.1 or later, or a vendor build with equivalent
security fixes, on every Swarm node. Docker Engine 27 is the compatibility
floor, not the security baseline. See [Linux installation](docs/release.md#linux).

## Install

After the alpha installer is published:

```sh
curl -fsSL https://install.microstacks.com | sh
```

On Linux, the installer reuses or installs Docker, starts a local manager if
Swarm is inactive, and directs only `microstacks.local` lookups to Microstacks.
Automatic DNS setup requires active `systemd-resolved`. If you manage your own
resolver, pass `--external-dns` and forward that suffix to `127.0.6.53:53` on
the same host. Use `--cli-only` to install only the executable.

Existing Swarm workers are not converted into managers, and the installer
does not open the Docker TCP API or grant new users access to the Docker socket.
See [Linux installation and testing](docs/release.md#linux).

On macOS, preview removal with `sh uninstall.sh --dry-run`. The uninstaller
backs up runtime state by default. See [the macOS removal notes](docs/release.md#uninstall)
for the legacy install and explicit purge options.

For source development:

```sh
go build -o build/stack .
go test ./...
```

## WordPress

Create a working directory. Each stack is stored in its own directory beneath
it.

```sh
mkdir wordpress-demo
cd wordpress-demo
```

Create the router:

```sh
stack map caddy:2 wordpress -- \
  caddy reverse-proxy --from :80 --to 127.0.0.1:80
```

Mount WordPress as the root component:

```sh
stack mount \
  --env WORDPRESS_DB_HOST=127.0.0.1:3306 \
  --env WORDPRESS_DB_USER=root \
  --env WORDPRESS_DB_PASSWORD=wordpress \
  wordpress:7.0.2 wordpress/
```

Import MySQL as a service dependency:

```sh
stack import \
  --env MYSQL_DATABASE=wordpress \
  --env MYSQL_ROOT_PASSWORD=wordpress \
  mysql:9.7.1 wordpress/mysql
```

Inspect the filesystem definition:

```sh
stack ls -r wordpress
```

```text
TYPE       IMAGE             HASH          BLOCK
ROUTER     caddy:2           ...           wordpress
COMPONENT  wordpress:7.0.2   ...           wordpress/
SERVICE    mysql:9.7.1       ...           wordpress/mysql
```

Deploy and inspect the Vector Map:

```sh
stack deploy wordpress wordpress.microstacks.local
stack ps -r wordpress.microstacks.local
```

```text
TYPE       IMAGE             NODE          NODEIP      STATUS   UPTIME  VECTOR
ROUTER     caddy:2           Microstacks   10.45.0.1   running  ...     wordpress.microstacks.local
COMPONENT  wordpress:7.0.2   Microstacks   10.45.0.1   running  ...     wordpress.microstacks.local/1
SERVICE    mysql:9.7.1       Microstacks   10.45.0.1   running  ...     wordpress.microstacks.local/mysql/1
```

Scale MySQL by one vector, then start the staged vector:

```sh
stack scale wordpress.microstacks.local/mysql
stack snap -r wordpress.microstacks.local/mysql
```

## Multi-node

The installer can set up a single-node Swarm. For a multi-node installation,
form the cluster with Docker, then record each worker API endpoint on its
Swarm node:

```sh
docker node update \
  --label-add com.microstacks.runtime.docker.endpoint=tcp://10.45.0.2:2375 \
  worker-1
```

Stage the Vector Map, then place each vector by node ID, hostname, or node IP:

```sh
stack deploy --stage wordpress wordpress.microstacks.local

stack snap wordpress.microstacks.local manager-1
stack snap wordpress.microstacks.local/1 manager-1
stack snap wordpress.microstacks.local/mysql/1 worker-1
```

Omitting `NODE` selects the Swarm manager. `-r` applies the placement to every
staged vector beneath the given map or path. Before starting a vector,
Microstacks pulls the workload image and prepares the selected node through
its Docker API.

When moving from an earlier alpha build, stop the previous runtime agent on
each node and recreate its Vector Maps.

Do not publish an unauthenticated Docker API. The alpha expects every node API
to be protected and reachable only from the trusted management network.

Remove the Vector Map and the filesystem definition independently:

```sh
stack kill -r wordpress.microstacks.local
stack rm -r wordpress
```

## Commands

Block Stack commands operate on the current directory:

| Command | Purpose |
| --- | --- |
| `map` | Create a router and Block Stack |
| `mount` | Add a component route |
| `import` | Add a service dependency |
| `ls` | List Block Stacks and blocks |
| `inspect` | Inspect a block specification |
| `update` | Update a block specification |
| `rm` | Remove a block or Block Stack |

Vector Map commands operate on the configured local Docker runtime:

| Command | Purpose |
| --- | --- |
| `deploy` | Stage a Block Stack as a Vector Map and start its vectors |
| `scale` | Add one staged vector to a vector path |
| `snap` | Start staged vectors on a selected Swarm node |
| `upgrade` | Reconcile vectors with their Block Stack |
| `diff` | Compare a vector with its Block Stack |
| `ps` | List Vector Maps and vectors |
| `kill` | Remove a vector or Vector Map |
| `logs` | Read vector logs |

Use `stack COMMAND --help` for command-specific flags.

## Runtime

`stack info` shows the runtime, the selected API endpoint, and whether the
endpoint is an active Swarm manager. It exits nonzero when the API is
unavailable or the node is not ready.

`stack ps` displays bare vector names and dependency paths. The
`docker://` prefix is still accepted on input for compatibility.

`MICROSTACKS_HOST` explicitly selects a Docker endpoint on either platform.
Without that override, macOS uses the Microstacks VM at
`tcp://127.0.6.7:1983`, even when `DOCKER_HOST` points to Docker Desktop.
On Linux, the CLI uses `DOCKER_HOST` when set and the native Docker socket
otherwise.

The release does not maintain a runtime database. Block Stacks are ordinary
files; Vector Maps are discovered from Docker service labels.

## Development

The module replacement in `go.mod` selects the sibling `stack` checkout:

```text
launch/
|-- shell/
`-- stack/
```

```sh
go test ./...
go vet ./...
MICROSTACKS_E2E=1 \
MICROSTACKS_E2E_MULTI=1 \
MICROSTACKS_E2E_EXAMPLES=1 \
  go test ./e2e -v -count=1 -timeout 45m
```

Load the runtime supplied with the alpha before running the E2E suite.
The suite provisions disposable Docker-in-Docker Swarms and covers
filesystem composition rules, lifecycle and reconciliation, virtual service
and transport addresses, relative and absolute component routes, component
selection after scaling, WordPress with MySQL, worker placement, and scaled
dependencies split across nodes. The example group additionally validates Redis
replication, Redis Cluster, MongoDB replication, and MongoDB sharding. Open WebUI
is excluded because it requires a local model workload.

See [CONTRIBUTING.md](CONTRIBUTING.md) and [SECURITY.md](SECURITY.md).

## License

Copyright 2026 Infranet Technologies, PBC. Authored by Ashish Thakwani.

Shell is source-available under the [Business Source License 1.1](LICENSE).
It may be used for development and evaluation; production use requires a
separate license until the change date. Each version transitions to the
[Mozilla Public License 2.0](LICENSE-MPL) four years after it is first publicly
distributed under BSL. Third-party dependencies retain their own licenses.
