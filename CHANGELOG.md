<!-- Copyright 2026 Infranet Technologies, PBC; Author: Ashish Thakwani
SPDX-License-Identifier: BUSL-1.1
Change Date: Four years after first public distribution of this version under BUSL-1.1.
Change License: MPL-2.0 (see LICENSE). -->

# Changelog

## v0.1.0-alpha.4

Fixed Ollama generation in the chatbot example. The default Overlay now
preserves the model runner's private loopback socket while rewriting binds
only for declared vector endpoints.

## v0.1.0-alpha.3

`stack deploy` can bind a router to a specific host IP address. Deployments
using a `.local` name continue to use a virtual loopback address.

## v0.1.0-alpha.2

Added support for loading Block Stacks from public GitHub repositories over HTTPS.

## v0.1.0-alpha.1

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

### Verification

- Pass 461 Docker end-to-end checks: 388 single-node, 32 multi-node, and 41
  application checks. The model-backed Open WebUI example was not run.
- Pass all 12 checks after a clean Apple Silicon macOS install with Docker
  Desktop quit, including deployment and HTTP via the installed
  `microstacks.local` resolver. Intel macOS was not tested.
- Pass eight Docker-in-Docker installer cases across seven distributions,
  including a clean Ubuntu install from Docker's signed package repository.
