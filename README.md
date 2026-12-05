<!-- Copyright 2026 Infranet Technologies, PBC; Author: Ashish Thakwani
SPDX-License-Identifier: BUSL-1.1
Change Date: Four years after first public distribution of this version under BUSL-1.1.
Change License: MPL-2.0 (see LICENSE). -->

# Microstacks Shell Interface

**Microstacks Shell** provides the `stack` command-line interface for defining,
deploying, and scaling distributed systems on Docker Swarm.

A distributed system is defined as a hierarchical **Block Stack** on the
filesystem. Dependencies use static virtual loopback endpoints rather than
infrastructure-assigned addresses, so application connectivity does not depend
on where individual services run. Deploying a Block Stack creates a **Vector
Map**, the running deployment whose vectors establish connectivity between
blocks.

For the architecture and Go API, see the
[Microstacks Stack repository](https://github.com/microstacks/stack).

This alpha release supports single-node and multi-node Docker Swarms on trusted
networks. It is intended for evaluation and development.

Microstacks supports **macOS and Linux only**. The bundled macOS runtime
requires Apple Silicon.

On macOS, Microstacks runs Docker Engine in its own VM. Docker Desktop is not
required.

## Requirements

- **macOS:** 14 (Sonoma) or later, on Apple Silicon.
- **Linux:** Kernel 6.6 or later.
- **Docker:** Docker Engine 27 or later on Linux (29.10.1 or later recommended).
- **Go:** 1.26 or later (source builds only).

## Install

Install the published alpha:

```sh
curl -fsSL https://install.microstacks.com | sh
```

For source development:

```sh
go build -o build/stack .
go test ./...
```

## Examples

Deploy these examples directly from GitHub. The guides show each Block Stack's
structure and the `scale` and `snap` steps for deployments that use `--stage`.

| Example | GitHub repository | Deploy |
| --- | --- | --- |
| [WordPress and MySQL](examples/wordpress/README.md) | [wordpress](https://github.com/microstacks/wordpress) | `stack deploy github.com/microstacks/wordpress` |
| [Redis replication](examples/redis-replication/README.md) | [redis-rs](https://github.com/microstacks/redis-rs) | `stack deploy --stage github.com/microstacks/redis-rs` |
| [Redis Cluster](examples/redis-cluster/README.md) | [redis-cluster-example](https://github.com/microstacks/redis-cluster-example) | `stack deploy --stage github.com/microstacks/redis-cluster-example redis-cluster.microstacks.local` |
| [MongoDB replica set](examples/mongodb-replica-set/README.md) | [mongo-rs](https://github.com/microstacks/mongo-rs) | `stack deploy --stage github.com/microstacks/mongo-rs` |
| [MongoDB sharded cluster](examples/mongodb-sharded-cluster/README.md) | [mongo-cluster](https://github.com/microstacks/mongo-cluster) | `stack deploy --stage github.com/microstacks/mongo-cluster` |
| [Open WebUI and Ollama](examples/open-webui/README.md) | [open-webui](https://github.com/microstacks/open-webui) | `stack deploy github.com/microstacks/open-webui` |

The same WordPress Block Stack also supports
[multi-node placement](https://github.com/microstacks/wordpress#deploy-on-multiple-nodes).

### Scale WordPress

After deploying WordPress, add and start a second WordPress vector without
scaling MySQL:

```sh
stack scale wordpress.microstacks.local/
stack snap wordpress.microstacks.local/2
```

## Commands

Deploy a Block Stack directly from a public GitHub repository:

```sh
stack deploy github.com/user/repo
stack deploy github.com/user/repo demo.microstacks.local
```

Place `.stack`, the root `.block` if present, and the block directories at the
repository root. If the stack uses internal links, use its Block Stack name
as the repository name. Shell uses `repo.microstacks.local` when no domain is
given. It reads manifests over HTTPS without a Git checkout and records the
exact commit with the Vector Map. Deploy only repositories you trust: their
manifests select the images, commands, and mounts.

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
| `info` | Show the Docker endpoint and check Swarm manager readiness |
| `ps` | List Vector Maps and vectors |
| `kill` | Remove a vector or Vector Map |
| `logs` | Read vector logs |

Use `stack COMMAND --help` for command-specific flags.

## Development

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
replication, Redis Cluster, MongoDB replication, and MongoDB sharding.

See [CONTRIBUTING.md](CONTRIBUTING.md) and [SECURITY.md](SECURITY.md).

## License

Copyright 2026 Infranet Technologies, PBC. Authored by Ashish Thakwani.

Shell is source-available under the [Business Source License 1.1](LICENSE).
It may be used for development and evaluation; production use requires a
separate license until the change date. Each version transitions to the
[Mozilla Public License 2.0](LICENSE-MPL) four years after it is first publicly
distributed under BSL. Third-party dependencies retain their own licenses.
