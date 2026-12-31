<!-- Copyright 2026 Infranet Technologies, PBC; Author: Ashish Thakwani
SPDX-License-Identifier: BUSL-1.1
Change Date: Four years after first public distribution of this version under BUSL-1.1.
Change License: MPL-2.0 (see LICENSE). -->

# Changelog

## 0.8.0-alpha

- Mount non-secret files declared in `.stack` or `.block` as read-only Docker
  Swarm configs. GitHub deployments fetch config files from the same commit as
  the manifest, and `stack upgrade` applies changes to config contents.
- List Block Stacks using absolute or relative checkout paths with `stack ls`,
  including renamed checkouts nested inside another stack.

## 0.7.2-alpha

- `stack deploy` prints an `Open:` URL after a successful deployment when
  the stack declares a browser entrypoint.
- On Linux, `uninstall.sh` removes Microstacks without deleting Docker
  volumes or Swarm services.

## 0.7.1-alpha

- Local HTTPS certificate setup is now opt-in on macOS and Windows.
  Use `--with-local-ca` on macOS or `-WithLocalCA` in Windows PowerShell
  to enable it.

## 0.7.0-alpha

- **Windows preview:** Install on Windows 11 (x64 and ARM64) with one
  PowerShell command. Run `stack.exe` directly from Windows. The installer
  uses Ubuntu 24.04 on WSL 2; no Docker Desktop is required.
- **Windows networking:** Named stacks get dedicated loopback addresses
  and support local HTTPS. In WSL NAT mode, containers can reach the Windows
  host at `host.edge.microstacks.local`.
- **DNS:** EDNS and TCP fallback preserve every endpoint in large discovery
  responses.
- **Stack links:** Use relative paths within a stack and public GitHub or
  StackHub HTTPS URLs across stacks. Replace legacy links before deploying.
- **macOS Sandbox:** Install from a digest-pinned image with optional
  local HTTPS. Router TLS files and shared Overlay files mount read-only.

## 0.6.1-alpha

- Fix fresh Linux installs that could fail before Docker finishes creating
  the Swarm gateway bridge (`docker_gwbridge`).

## 0.6.0-alpha

- Resolve dependencies through Manager Overlay without a running router or a
  discovery socket. Workers can follow a private manager hostname when its
  IP address changes.
- Let the parent Overlay choose among scaled HTTP instances while keeping
  direct access to each instance.
- Remove the host runtime-directory mount from Linux and macOS vectors and
  host Overlay.

## 0.5.0-alpha

- Use reverse SSH for both direct dependencies and explicit links, so multiple
  consumers such as Open WebUI and OpenClaw can share the same Ollama instance.
- Stop reporting CLI deployments to StackHub. Deploying from StackHub URLs
  remains supported.

## 0.4.0-alpha

- Report deploy requests for public StackHub listings so their deploy counts
  can update. Browsing a listing or deploying directly from GitHub does not
  increment its count.

## 0.3.0-alpha

- Deploy public Block Stacks from StackHub URLs. Each deployment records the
  exact GitHub commit imported by StackHub.
- Fix clean macOS Sandbox installs. Sandbox starts without the legacy guest
  agent, so the current Overlay can serve application traffic on first deploy.

## 0.2.0-alpha

Vectors can start and connect to their private dependencies while the router
is still staged. Dependency discovery runs on each node and does not require
the router to be running. Public ingress and workload addresses are unchanged.

## 0.1.0-alpha

On Linux, deploy to all IPv4 interfaces with `stack deploy STACK 0.0.0.0`, or
select a specific host IP. Deployments using a `.local` name continue to use
a virtual loopback address.

Recover dependency listeners without closing their SSH sessions or interrupting
active streams. A failed channel only closes its own connection.

Fixed Ollama generation in the chatbot example. The default Overlay now
preserves the model runner's private loopback socket while rewriting binds
only for declared vector endpoints.

Added support for loading Block Stacks from public GitHub repositories over HTTPS.

Define your stack once and deploy it anywhere. This is the first public release
of Microstacks.

### Block Stack

A Block Stack is the filesystem definition of an application. It describes a
stack as a dependency hierarchy of router, component, and service blocks.

### Vector Map

A Vector Map is a deployment of a Block Stack. It lets you deploy and scale
individual block instances, called vectors, on a single node or across
multiple nodes.

### Capabilities

This alpha supports single-node and multi-node Docker Swarm deployments.

- `stack map`: Create a Block Stack and define its router.
- `stack mount`: Mount a component at an HTTP path.
- `stack import`: Add a service dependency to the stack.
- `stack deploy`: Deploy a Block Stack as a Vector Map, or stage it for later
  placement.
- `stack snap`: Place and start staged vectors on a selected node.
- `stack scale`: Stage one additional vector at an existing vector path.

### Installation

- Install natively on Linux (amd64 and arm64) with rootful Docker Engine. Use
  Engine 29.10.1 or later, or a vendor build with equivalent security fixes.
  The installer can set up a single-node Swarm when needed.
- Configure split DNS for `microstacks.local` on Linux hosts running
  `systemd-resolved` without changing the system's default DNS routes.
- On Apple Silicon Macs, pull the VM bundle from Docker Hub by digest without
  requiring Docker. Start the VM and wait for the Swarm manager and local DNS.
- Use `--cli-only` to update the executable without restarting the runtime
  or changing DNS.
