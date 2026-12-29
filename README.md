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

Microstacks supports **macOS and Linux**, with a **Windows preview** on WSL 2.
The bundled macOS runtime requires Apple Silicon.

On macOS, Microstacks runs Docker Engine in its own VM. Docker Desktop is not
required.

## Requirements

- **macOS:** 14 (Sonoma) or later, on Apple Silicon.
- **Linux:** Kernel 6.6 or later.
- **Windows:** x64 or ARM64 Windows 11 with Ubuntu 24.04 on WSL 2 and systemd
  enabled inside Ubuntu. The Windows host gateway alias requires WSL NAT mode.
- **Docker:** Docker Engine 27 or later on Linux (29.10.1 or later recommended).
- **Go:** 1.26 or later (source builds only).

## Install

Install the published alpha:

```sh
curl -sSL https://install.microstacks.com | sh
```

For the Windows preview, run this in Administrator PowerShell as the Windows
user who will run Stack:

```powershell
irm https://github.com/microstacks/shell/releases/download/v0.7.2-alpha/install.ps1 | iex
```

The installer sets up WSL 2 and official Ubuntu 24.04 when missing, runs the
standard Linux installer in Ubuntu, and puts `stack.exe` on your Windows PATH.
It assigns each `*.microstacks.local` stack a dedicated Windows loopback address.
The Windows edge listens on the router's published ports and carries traffic
over a reverse tunnel from WSL, including HTTPS and other TCP protocols.
It reuses an existing Ubuntu 24.04 WSL 2 distro. If Windows requests a reboot,
restart and run the same command again. Then open a new Command Prompt and
run `stack.exe info`. The launcher runs the Linux CLI as root inside Ubuntu
for local Docker access, not as an administrator on Windows.

For a manual install without the Windows launcher, open Ubuntu with
`wsl -d Ubuntu-24.04` (use the registered name from `wsl -l -v` if it differs).

Inside Ubuntu, check that `ps -p 1 -o comm=` prints `systemd`.
See [Microsoft's systemd setup instructions](https://learn.microsoft.com/windows/wsl/systemd)
if systemd is not enabled. Run the standard Linux installer:

```sh
curl -fsSL https://install.microstacks.com | sh -s -- --external-dns
sudo stack info
```

`--external-dns` leaves Ubuntu's resolver alone. No bundled distro,
Microstacks VM, or Docker Desktop is required. Use `0.0.0.0` at deploy time
to test ingress inside Ubuntu, then
open the app from Ubuntu at `http://127.0.0.1`. The manual Linux-only setup does
not configure Windows-side `.local` DNS or trusted HTTPS. The Windows installer
keeps named stacks on loopback. A deployment explicitly bound to `0.0.0.0`
can use Windows LAN addresses, subject to the host firewall.
The [gateway DNS smoke test](tests/windows/host-edge-dns.sh) runs inside Ubuntu
and checks `host.edge.microstacks.local` from a disposable container.

### Uninstall on Linux

Run `sh uninstall.sh --dry-run` to preview the changes, then run
`sh uninstall.sh` from a checkout or with the `uninstall.sh` release asset.
This removes the CLI, the managed host Overlay, and the installer-managed
split DNS service if present. Docker Engine, Swarm services, and volumes are
preserved, but Microstacks apps on this node can go offline. Use `--cli-only`
to remove just the CLI, and set `MICROSTACKS_PREFIX` if you installed to a
custom prefix.

### Local HTTP and HTTPS

`stack deploy` exposes the ports configured by the stack's router. The router,
not the deploy command, chooses whether to serve HTTP or HTTPS. Open an HTTP
stack at `http://<name>.microstacks.local`.

To print a browser URL after deploy, add the
`com.microstacks.block.open.url` label to the gateway's `.stack` manifest.
For example, `"http://{host}/"` or `"https://{host}:8443/app"`. Stack fills
in the deployment domain or IP and leaves the router unchanged. A wildcard
bind shows `<deployment-host>` instead of an unusable `0.0.0.0` link.
Stacks without the label and staged-only deployments do not print a link.

The installer does not create a Sandbox certificate authority (CA) or ask to
trust one unless you opt in.

To enable trusted Sandbox HTTPS on macOS when needed:

```sh
curl -sSL https://install.microstacks.com | sh -s -- --with-local-ca
```

On Windows, download the installer and run it with `-WithLocalCA` in
Administrator PowerShell:

```powershell
$installer = Join-Path $env:TEMP 'microstacks-install.ps1'
Invoke-WebRequest https://github.com/microstacks/shell/releases/download/v0.7.2-alpha/install.ps1 -OutFile $installer
& $installer -WithLocalCA
```

Trusting the Sandbox CA requires approval. Declining does not stop installation.

The CA signing key stays on the Mac or inside WSL. The wildcard server
certificate, its key, and the Caddyfile are in the `microstacks-local-tls` volume.
HTTPS routers mount that volume read-only. Try the
[local HTTPS example](examples/local-https) from a checkout of this repository:

```sh
stack deploy "$PWD/examples/local-https" local-https.microstacks.local
curl -f https://local-https.microstacks.local/
```

For source development:

```sh
go build -o build/stack .
go test ./...
```

## Block Links

A `link` in a `.block` is relative to that manifest's directory. For
example, `config/redis/.block` uses `"link": "../../redis"` to refer to
`redis/.block` in the same stack. Point at `.stack` to link to its router
instead of its root block. From the workspace, create a link by running:

```sh
stack import ./example/redis example/config/redis
```

Links to another stack must use a public GitHub or StackHub HTTPS URL.
They reference the other stack's router and do not deploy it. Absolute
paths, paths leaving the checkout, and legacy `stack-name/block` manifest
references are not accepted. From inside a checkout, use `stack ls -r .` or
`stack deploy . example.microstacks.local`. An explicit domain lets you deploy
even when the directory name itself is not a valid DNS label.

## WordPress and MySQL

In a fresh working directory, create a Caddy router, mount WordPress at the
root, and import MySQL as its service dependency:

```sh
stack map caddy:2 wordpress -- caddy reverse-proxy --from :80 --to 127.0.0.1:80
stack mount \
  --env WORDPRESS_DB_HOST=127.0.0.1:3306 \
  --env WORDPRESS_DB_NAME=wordpress \
  --env WORDPRESS_DB_USER=wordpress \
  --env WORDPRESS_DB_PASSWORD=wordpress \
  wordpress:7.0.2 wordpress/
stack import \
  --env MYSQL_DATABASE=wordpress \
  --env MYSQL_USER=wordpress \
  --env MYSQL_PASSWORD=wordpress \
  --env MYSQL_RANDOM_ROOT_PASSWORD=yes \
  mysql:9.7.1 wordpress/mysql
```

Inspect the Block Stack on disk:

```sh
stack ls -r wordpress
```

```text
TYPE       IMAGE            HASH  BLOCK
ROUTER     caddy:2          ...   wordpress
COMPONENT  wordpress:7.0.2  ...   wordpress/
SERVICE    mysql:9.7.1      ...   wordpress/mysql
```

Deploy the Block Stack and inspect its running Vector Map:

```sh
stack deploy wordpress
stack ps -r wordpress.microstacks.local
```

```text
TYPE       IMAGE            NODE     NODEIP   STATUS   UPTIME  VECTOR
ROUTER     caddy:2          sandbox  ...      running  ...     wordpress.microstacks.local
COMPONENT  wordpress:7.0.2  sandbox  ...      running  ...     wordpress.microstacks.local/1
SERVICE    mysql:9.7.1      sandbox  ...      running  ...     wordpress.microstacks.local/mysql/1
```

Open [WordPress](http://wordpress.microstacks.local/). To add and start a
second WordPress vector without scaling MySQL:

```sh
stack scale wordpress.microstacks.local/
stack snap wordpress.microstacks.local/2
```

The [WordPress guide](examples/wordpress/README.md) also shows how to deploy
the same Block Stack directly from GitHub and
[place WordPress and MySQL on separate Swarm nodes](examples/wordpress/README.md#deploy-on-multiple-nodes).

## Manager DNS

For a multi-node Swarm, set `MICROSTACKS_MANAGER_DNS` to a private DNS name
when deploying or snapping a Vector Map. The name must resolve to a private
IPv4 address reachable from every worker. Workers use their host resolver to
look up the name; set `MICROSTACKS_MANAGER_DNS_BOOTSTRAP` to an independent
resolver's IP if the host resolver can't resolve it without Manager Overlay.
Hostname mode requires an Overlay image that supports it.

Vectors placed in hostname mode keep their node-local resolver when the
manager's DNS record changes. This does not change Swarm's advertised
manager address or migrate existing vectors configured with the old resolver.

## More Examples

Deploy these examples directly from GitHub. The linked guides show how each
Block Stack is structured.

- [AI Chatbot (OpenWebUI + Ollama)](examples/open-webui/README.md)

  Recommended: Linux with 4 CPU cores, 8 GB of RAM, and 20 GB of free disk
  space. No GPU is required for the default model.

  ```sh
  stack deploy github.com/microstacks/chatbot
  ```

- [Redis replication](examples/redis-replication/README.md)

  ```sh
  stack deploy --stage github.com/microstacks/redis-rs
  stack scale redis-rs.microstacks.local/redis
  stack scale redis-rs.microstacks.local/redis
  stack snap -r redis-rs.microstacks.local
  ```

- [Redis Cluster](examples/redis-cluster/README.md)

  ```sh
  stack deploy --stage github.com/microstacks/redis-cluster-example redis-cluster.microstacks.local
  stack scale redis-cluster.microstacks.local/redis
  stack scale redis-cluster.microstacks.local/redis
  stack scale redis-cluster.microstacks.local/redis
  stack scale redis-cluster.microstacks.local/redis
  stack scale redis-cluster.microstacks.local/redis
  stack snap -r redis-cluster.microstacks.local
  ```

- [MongoDB replica set](examples/mongodb-replica-set/README.md)

  ```sh
  stack deploy --stage github.com/microstacks/mongo-rs
  stack scale mongo-rs.microstacks.local/mongo
  stack scale mongo-rs.microstacks.local/mongo
  stack snap -r mongo-rs.microstacks.local
  ```

- [MongoDB sharded cluster](examples/mongodb-sharded-cluster/README.md)

  ```sh
  stack deploy --stage github.com/microstacks/mongo-cluster
  stack scale mongo-cluster.microstacks.local/query/config
  stack scale mongo-cluster.microstacks.local/query/config
  stack scale mongo-cluster.microstacks.local/query/shard0
  stack scale mongo-cluster.microstacks.local/query/shard1
  stack snap -r mongo-cluster.microstacks.local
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
| `info` | Show the Docker endpoint and check Swarm manager readiness |
| `ps` | List Vector Maps and vectors |
| `kill` | Remove a vector or Vector Map |
| `logs` | Read vector logs |

With `stack deploy STACK [TARGET]`, a `.local` name uses a virtual loopback
address. To listen on a specific host IP, use `stack deploy STACK 192.168.1.50`.
On native Linux, use `stack deploy STACK 0.0.0.0` to listen on all IPv4
interfaces. This exposes the router ports wherever the host firewall allows
connections.
An IP target keeps the default Vector Map name, `STACK.microstacks.local`.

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
