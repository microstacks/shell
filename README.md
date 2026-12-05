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

After installing Microstacks, run each example in a fresh working directory.

| Example | GitHub repository | Shows |
| --- | --- | --- |
| [WordPress and MySQL](examples/wordpress/README.md) | [wordpress](https://github.com/microstacks/wordpress) | Deploy on one node or [place vectors on multiple nodes](https://github.com/microstacks/wordpress#deploy-on-multiple-nodes). |
| [Redis replication](examples/redis-replication/README.md) | [redis-rs](https://github.com/microstacks/redis-rs) | Run a primary and two replicas behind a Redis Insight UI. |
| [Redis Cluster](examples/redis-cluster/README.md) | [redis-cluster-example](https://github.com/microstacks/redis-cluster-example) | Bootstrap a six-instance Redis Cluster. |
| [MongoDB replica set](examples/mongodb-replica-set/README.md) | [mongo-rs](https://github.com/microstacks/mongo-rs) | Initialize three MongoDB members with stable instance endpoints. |
| [MongoDB sharded cluster](examples/mongodb-sharded-cluster/README.md) | [mongo-cluster](https://github.com/microstacks/mongo-cluster) | Compose a query router, config servers, and two shards. |
| [Open WebUI and Ollama](examples/open-webui/README.md) | [open-webui](https://github.com/microstacks/open-webui) | Connect a web UI to a model server and pull a model at deployment. |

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

When building from source, check out `microstacks/stack` as a sibling directory
named `stack`. Shell's `go.mod` resolves it at `../stack`.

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
