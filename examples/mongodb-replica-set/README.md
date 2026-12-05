<!-- Copyright 2026 Infranet Technologies, PBC; Author: Ashish Thakwani
SPDX-License-Identifier: BUSL-1.1
Change Date: Four years after first public distribution of this version under BUSL-1.1.
Change License: MPL-2.0 (see ../../LICENSE). -->

# MongoDB Replica Set

Requires [Microstacks alpha.2](https://github.com/microstacks/shell/releases/tag/v0.1.0-alpha.2) or later.

Source: [microstacks/mongo-rs](https://github.com/microstacks/mongo-rs).

## Structure

Router: Caddy.

```text
/                      Compass Web (component)
|-- mongo              MongoDB (service: 1 primary, 2 secondaries)
|   `-- mongo          -> /mongo (peer link)
`-- config             Replica set setup (one-shot service)
    `-- mongo          -> /mongo
```

## Deploy

```sh
stack deploy --stage github.com/microstacks/mongo-rs
stack scale mongo-rs.microstacks.local/mongo
stack scale mongo-rs.microstacks.local/mongo
stack snap -r mongo-rs.microstacks.local
```

Open [Compass Web](http://mongo-rs.microstacks.local/) after the replica set elects a primary.
