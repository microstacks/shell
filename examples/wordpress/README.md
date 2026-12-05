<!-- Copyright 2026 Infranet Technologies, PBC; Author: Ashish Thakwani
SPDX-License-Identifier: BUSL-1.1
Change Date: Four years after first public distribution of this version under BUSL-1.1.
Change License: MPL-2.0 (see ../../LICENSE). -->

# WordPress and MySQL

Requires [Microstacks alpha.2](https://github.com/microstacks/shell/releases/tag/v0.1.0-alpha.2) or later.

Source: [microstacks/wordpress](https://github.com/microstacks/wordpress).

## Structure

Router: Caddy.

```text
/                      WordPress (component)
`-- mysql              MySQL (service)
```

## Deploy

```sh
stack deploy github.com/microstacks/wordpress
```

Open [WordPress](http://wordpress.microstacks.local/). WordPress reaches MySQL at `127.0.0.1:3306`.

## Scale

Add and start a second WordPress vector without scaling MySQL:

```sh
stack scale wordpress.microstacks.local/
stack snap wordpress.microstacks.local/2
```

## Deploy on Multiple Nodes

Use the same Block Stack on an existing Swarm. Run against its manager and
replace `worker-1` and the sample API endpoint with your worker's details.

```sh
docker node update \
  --label-add com.microstacks.runtime.docker.endpoint=tcp://10.45.0.2:2375 worker-1
stack deploy --stage github.com/microstacks/wordpress wordpress-multi.microstacks.local
stack snap wordpress-multi.microstacks.local
stack snap wordpress-multi.microstacks.local/mysql/1 worker-1
stack snap wordpress-multi.microstacks.local/1
```

Open [WordPress](http://wordpress-multi.microstacks.local/). The router and
WordPress run on the manager; MySQL runs on the worker. The endpoint stays
`127.0.0.1:3306`.
