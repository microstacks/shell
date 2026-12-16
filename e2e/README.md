<!-- Copyright 2026 Infranet Technologies, PBC; Author: Ashish Thakwani
SPDX-License-Identifier: BUSL-1.1
Change Date: Four years after first public distribution of this version under BUSL-1.1.
Change License: MPL-2.0 (see LICENSE). -->

# Alpha end-to-end tests

The `Docker e2e` GitHub Actions workflow runs each pushed commit in Shell,
Stack, and Overlay. Pull requests also test the proposed merge. Core Swarm
tests, application examples, Open WebUI generation, and a cold Qwen download
run on separate hosted Linux runners and upload their JSON logs. Shell tests
its pinned Stack dependency; Stack and Overlay runs test the revision being
pushed with the Shell harness. No release is published by this workflow.

For model jobs that need more disk space, set `MICROSTACKS_E2E_RUNNER` to a
larger GitHub-hosted Linux runner label. Do not use a persistent runner for
untrusted pull requests: the suite starts privileged Docker containers.
Push at most 64 commits at a time so all four suites fit in the job matrix.

With Docker running and the alpha runtime image loaded, run from Shell:

```sh
MICROSTACKS_E2E=1 MICROSTACKS_E2E_MULTI=1 MICROSTACKS_E2E_EXAMPLES=1 \
  go test ./e2e -count=1 -timeout 45m -json
```

Each group creates its own Docker-in-Docker Swarm and temporary Block Stacks.
The placement group creates two workers; the other groups use one manager.
Count named leaf cases in the JSON results, not their parent groups.
Set `MICROSTACKS_E2E_PREFETCH=1` to pull the public fixtures into the disposable
nodes with the Docker CLI before running a suite. This uses normal Docker
registry authentication when configured and avoids anonymous metadata lookups.
`MICROSTACKS_E2E_PREFETCH_TIMEOUT` overrides the five-minute timeout per image
and per node (for example, `20m`).

The GitHub and StackHub tests use the workflow's read-only GitHub token for
GitHub metadata in CI so they do not share the hosted runner's anonymous REST
quota. Local runs can set `MICROSTACKS_E2E_GITHUB_TOKEN` or omit it for anonymous
access. StackHub lookups and raw manifest downloads remain unauthenticated.

To test the public StackHub lookup end to end, choose a public listing whose
application serves HTTP at `/`, and independently verify the GitHub commit
imported into the listing:

```sh
MICROSTACKS_E2E=1 \
  MICROSTACKS_E2E_STACKHUB_URL=stackhub.cloud/OWNER/STACK \
  MICROSTACKS_E2E_STACKHUB_SOURCE='https://github.com/OWNER/REPO?ref=COMMIT' \
  go test ./e2e -run '^TestStackHubDeployment$' -count=1
```

| Original coverage | Alpha coverage |
| --- | --- |
| Basic, composition, and fundamentals | `BasicContracts`, `CompositionContracts`, `DependencyCycles`, `ServiceRoot`, and `LinksAndRemoval`: root rules, nested blocks, inspection, local references, self-links, and shared dependency removal. |
| Deploy and lifecycle | `DeploymentContracts`, `LateDependency`, `VectorLifecycle`, `DiffTopology`, and `InventoryAndTeardown`: independent deployments, staging, scaling, upgrades, drift, inventory, logs, and removal. |
| Routes, source addresses, and runtime ingress | `AddressVirtualizationAndRoutes`, `KernelBindings`, and `Ingress`: nested routing, virtual endpoints, IPv4 and dual-stack sockets, TCP and HTTP source addresses, DNS, and direct HTTP and TCP ingress. |
| Startup and task state | `DockerStartup` and `CurrentTaskStatus`: readiness gates, image-pull failure and retry, one-shot exit, and replacement of a failed task. |
| Multi-node placement | `ManagerAndWorker`, `WorkerToWorker`, and `MapsOnEachWorker`: placement by hostname, node ID, and IP; connectivity and independent scaling across nodes. |
| Application examples | `WordPressMySQL`, `RedisReplicaSet`, `RedisCluster`, `MongoReplicaSet`, and `MongoCluster`. The model-backed Open WebUI case remains opt-in. |

Run `go test ./...` in both Shell and Stack for their focused Go tests, including
filesystem persistence, validation, projection into Docker Swarm, container
entrypoints, and health-check and restart policies.

The Docker-only alpha suite does not run the old Kubernetes, runtime `bind`,
board registration, NAT traversal, or service mobility cases. Host networking
and installer verification need the actual release runtime bundle. With the
release binary on `PATH` and the installed macOS runtime running, check
installation, deployment, and host DNS separately:

```sh
MICROSTACKS_E2E_HOST=1 go test ./e2e -run '^TestInstalledRuntimeSmoke$' -count=1
```

This creates and removes only a uniquely named smoke deployment. It does not
install software or restart the runtime. Performance benchmarks are separate
from these functional tests.
