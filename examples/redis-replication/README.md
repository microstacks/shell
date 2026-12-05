<!-- Copyright 2026 Infranet Technologies, PBC; Author: Ashish Thakwani
SPDX-License-Identifier: BUSL-1.1
Change Date: Four years after first public distribution of this version under BUSL-1.1.
Change License: MPL-2.0 (see ../../LICENSE). -->

# Redis Replication

Run Redis Insight with one Redis primary and two replicas. From Redis Insight,
the three service instances are reachable at `127.0.0.1`, `127.0.0.2`, and
`127.0.0.3` on port `6379`. The self-import lets the replicas reach instance 1.

## Deploy

Run in a fresh working directory:

```sh
stack map caddy:2 redis-rs -- \
  caddy reverse-proxy --from :80 --to 127.0.0.1:80

stack mount redis/redisinsight:3.8.0 redis-rs/

stack import --env 'N=${INSTANCE#1}' redis:8.8.1 redis-rs/redis -- \
  redis-server '${N:+--replicaof}' '${N:+127.0.0.1}' '${N:+6379}'

stack import redis-rs/redis redis-rs/redis/redis

stack deploy --stage redis-rs redis-rs.microstacks.local
stack scale redis-rs.microstacks.local/redis
stack scale redis-rs.microstacks.local/redis
stack snap -r redis-rs.microstacks.local

stack ls -r redis-rs
stack ps -r redis-rs.microstacks.local
```

Open [Redis Insight](http://redis-rs.microstacks.local/) and add the three Redis
endpoints. In the workbench, run `ROLE` to check the primary and replicas. Set a
key on the primary and read it from either replica to verify replication.

## Clean Up

```sh
stack kill -r redis-rs.microstacks.local
stack rm -r redis-rs
```
