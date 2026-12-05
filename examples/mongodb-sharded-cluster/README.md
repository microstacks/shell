<!-- Copyright 2026 Infranet Technologies, PBC; Author: Ashish Thakwani
SPDX-License-Identifier: BUSL-1.1
Change Date: Four years after first public distribution of this version under BUSL-1.1.
Change License: MPL-2.0 (see ../../LICENSE). -->

# MongoDB Sharded Cluster

Requires [Microstacks alpha.2](https://github.com/microstacks/shell/releases/tag/v0.1.0-alpha.2) or later.

Source: [microstacks/mongo-cluster](https://github.com/microstacks/mongo-cluster).

## Structure

Router: Caddy.

```text
/                      Compass Web (component)
|-- query              mongos (service)
|   |-- config         Config servers (service: 3 instances)
|   |   |-- config     -> /query/config
|   |   |-- shard0     -> /query/shard0
|   |   `-- shard1     -> /query/shard1
|   |-- query          -> /query
|   |-- shard0         Shard 0 (service: 2 instances)
|   |   |-- config     -> /query/config
|   |   `-- shard0     -> /query/shard0
|   `-- shard1         Shard 1 (service: 2 instances)
|       |-- config     -> /query/config
|       `-- shard1     -> /query/shard1
|-- init               Replica set setup (one-shot service)
|   |-- config         -> /query/config
|   |-- shard0         -> /query/shard0
|   `-- shard1         -> /query/shard1
`-- config             Shard registration (one-shot service)
    |-- query          -> /query
    |-- shard0         -> /query/shard0
    `-- shard1         -> /query/shard1
```

## Deploy

```sh
stack deploy --stage github.com/microstacks/mongo-cluster
stack scale mongo-cluster.microstacks.local/query/config
stack scale mongo-cluster.microstacks.local/query/config
stack scale mongo-cluster.microstacks.local/query/shard0
stack scale mongo-cluster.microstacks.local/query/shard1
stack snap -r mongo-cluster.microstacks.local
```

Open [Compass Web](http://mongo-cluster.microstacks.local/) after the `init` and `config` jobs complete.
