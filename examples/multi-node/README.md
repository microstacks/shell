<!-- Copyright 2026 Infranet Technologies, PBC; Author: Ashish Thakwani
SPDX-License-Identifier: BUSL-1.1
Change Date: Four years after first public distribution of this version under BUSL-1.1.
Change License: MPL-2.0 (see ../../LICENSE). -->

# WordPress on Multiple Nodes

Place the WordPress router and root on the Swarm manager and the MySQL vector
on a worker. WordPress still connects to MySQL at `127.0.0.1:3306`.

Use an existing Docker Swarm with a worker. In a fresh working directory,
follow [Define](../wordpress/README.md#define) to create the WordPress Block
Stack. Do not run its deployment commands yet.

Register the worker's reachable Docker API endpoint from the manager. Replace
the sample endpoint and node name with those of your worker.

```sh
docker node update \
  --label-add com.microstacks.runtime.docker.endpoint=tcp://10.45.0.2:2375 \
  worker-1
```

Keep the Docker API on a trusted management network. Do not expose an
unauthenticated API to the Internet.

## Deploy

Stage the map and start the three vectors separately. Omitting the node
argument places a vector on the manager.

```sh
stack deploy --stage wordpress wordpress-multi.microstacks.local

stack snap wordpress-multi.microstacks.local
stack snap wordpress-multi.microstacks.local/mysql/1 worker-1
stack snap wordpress-multi.microstacks.local/1

stack ps -r wordpress-multi.microstacks.local
```

The `NODE` column should show the router and WordPress on the manager and
MySQL on your worker. Open
[wordpress-multi.microstacks.local](http://wordpress-multi.microstacks.local/)
from a client that resolves the deployment domain.

## Clean Up

```sh
stack kill -r wordpress-multi.microstacks.local
stack rm -r wordpress
```
