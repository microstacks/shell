<!-- Copyright 2026 Infranet Technologies, PBC; Author: Ashish Thakwani
SPDX-License-Identifier: BUSL-1.1
Change Date: Four years after first public distribution of this version under BUSL-1.1.
Change License: MPL-2.0 (see ../../LICENSE). -->

# Redis Cluster

Requires [Microstacks alpha.2](https://github.com/microstacks/shell/releases/tag/v0.1.0-alpha.2) or later.

Source: [microstacks/redis-cluster-example](https://github.com/microstacks/redis-cluster-example).

## Structure

Router: Caddy.

```text
/                      Redis Insight (component)
|-- redis              Redis (service: 3 primaries, 3 replicas)
|   `-- redis          -> /redis (peer link)
`-- config             Cluster setup (one-shot component)
    `-- redis          -> /redis
```

## Deploy

```sh
stack deploy --stage github.com/microstacks/redis-cluster-example redis-cluster.microstacks.local
stack scale redis-cluster.microstacks.local/redis
stack scale redis-cluster.microstacks.local/redis
stack scale redis-cluster.microstacks.local/redis
stack scale redis-cluster.microstacks.local/redis
stack scale redis-cluster.microstacks.local/redis
stack snap -r redis-cluster.microstacks.local
```

Open [Redis Insight](http://redis-cluster.microstacks.local/) after the configuration job completes. The seed endpoint inside Redis Insight is `127.0.0.1:6379`.
