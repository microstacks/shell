<!-- Copyright 2026 Infranet Technologies, PBC; Author: Ashish Thakwani
SPDX-License-Identifier: BUSL-1.1
Change Date: Four years after first public distribution of this version under BUSL-1.1.
Change License: MPL-2.0 (see LICENSE). -->

# Changelog

## v0.1.0-alpha.2

- Place staged vectors on Docker Swarm nodes by ID, hostname, or node IP.
- Prepare each selected worker through its Docker API without installing the
  `stack` CLI on that node.
- Add an isolated two-node DIND test for placement and cross-node dependency
  traffic.
- Continue to exclude Kubernetes, cross-cloud binding, and service mobility.

## v0.1.0-alpha.1

- Build Block Stacks with `map`, `mount`, and `import`.
- Deploy and inspect single-host Docker Vector Maps.
- Scale, snap, upgrade, diff, log, and remove local vectors.
- Add a focused, opt-in Docker end-to-end suite.
- Exclude Kubernetes, multi-host, federation, and service-mobility commands.
