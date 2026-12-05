<!-- Copyright 2026 Infranet Technologies, PBC; Author: Ashish Thakwani
SPDX-License-Identifier: BUSL-1.1
Change Date: Four years after first public distribution of this version under BUSL-1.1.
Change License: MPL-2.0 (see ../../LICENSE). -->

# Redis Cluster

Run six Redis vectors with three primaries and one replica per primary.
A one-shot configuration component creates the cluster after all six Redis
endpoints are reachable.

## Deploy

Run in a fresh working directory:

```sh
stack map caddy:2 redis-cluster -- \
  caddy reverse-proxy --from :80 --to 127.0.0.1:80

stack mount \
  --env RI_REDIS_HOST=127.0.0.1 \
  --env RI_REDIS_PORT=6379 \
  redis/redisinsight:3.8.0 redis-cluster/

stack import --endpoint 16379/tcp redis:8.8.1 redis-cluster/redis -- \
  redis-server --cluster-enabled yes --appendonly yes \
    --cluster-announce-ip '${BIND_ADDR}'

stack import redis-cluster/redis redis-cluster/redis/redis

stack mount --no-restart \
  --require '127.0.0.1:6379,127.0.0.2:6379,127.0.0.3:6379,127.0.0.4:6379,127.0.0.5:6379,127.0.0.6:6379' \
  redis:8.8.1 redis-cluster/config -- \
  redis-cli --cluster create \
    127.0.0.1:6379 127.0.0.2:6379 127.0.0.3:6379 \
    127.0.0.4:6379 127.0.0.5:6379 127.0.0.6:6379 \
    --cluster-replicas 1 --cluster-yes

stack import redis-cluster/redis redis-cluster/config/redis

stack deploy --stage redis-cluster redis-cluster.microstacks.local
for replica in 2 3 4 5 6; do
  stack scale redis-cluster.microstacks.local/redis
done
stack snap -r redis-cluster.microstacks.local

stack ls -r redis-cluster
stack ps -r redis-cluster.microstacks.local
stack logs redis-cluster.microstacks.local/config/1
```

After the configuration job completes, open
[Redis Insight](http://redis-cluster.microstacks.local/). Use
`127.0.0.1:6379` as the seed endpoint if it is not already configured.
`CLUSTER INFO` should report `cluster_state:ok`.

## Clean Up

```sh
stack kill -r redis-cluster.microstacks.local
stack rm -r redis-cluster
```
