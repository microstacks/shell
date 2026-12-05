<!-- Copyright 2026 Infranet Technologies, PBC; Author: Ashish Thakwani
SPDX-License-Identifier: BUSL-1.1
Change Date: Four years after first public distribution of this version under BUSL-1.1.
Change License: MPL-2.0 (see ../../LICENSE). -->

# Redis Replication

Requires [Microstacks alpha.2](https://github.com/microstacks/shell/releases/tag/v0.1.0-alpha.2) or later.

Source: [microstacks/redis-rs](https://github.com/microstacks/redis-rs).

## Structure

Router: Caddy.

```text
/                      Redis Insight (component)
`-- redis              Redis (service: 1 primary, 2 replicas)
    `-- redis          -> /redis (peer link)
```

## Deploy

```sh
stack deploy --stage github.com/microstacks/redis-rs
stack scale redis-rs.microstacks.local/redis
stack scale redis-rs.microstacks.local/redis
stack snap -r redis-rs.microstacks.local
```

Open [Redis Insight](http://redis-rs.microstacks.local/). From Redis Insight, the primary and replicas are at `127.0.0.1:6379`, `127.0.0.2:6379`, and `127.0.0.3:6379`.
