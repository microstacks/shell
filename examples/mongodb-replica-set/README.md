<!-- Copyright 2026 Infranet Technologies, PBC; Author: Ashish Thakwani
SPDX-License-Identifier: BUSL-1.1
Change Date: Four years after first public distribution of this version under BUSL-1.1.
Change License: MPL-2.0 (see ../../LICENSE). -->

# MongoDB Replica Set

Run a MongoDB replica set with one primary and two secondaries. The members
use `1.localhost`, `2.localhost`, and `3.localhost` rather than container IPs.
The configuration service waits for the members, initializes the replica set,
and exits.

## Deploy

Run in a fresh working directory:

```sh
stack map caddy:2 mongo-rs -- \
  caddy reverse-proxy --from :80 --to 127.0.0.1:80

stack mount --require 127.0.0.1:27017 --http-port 8080 \
  --env 'CW_MONGO_URI=mongodb://1.localhost:27017,2.localhost:27017,3.localhost:27017/?replicaSet=rs0' \
  haohanyang/compass-web:latest mongo-rs/

stack import mongo:8.3.7 mongo-rs/mongo -- \
  mongod --replSet rs0 --bind_ip '${INSTANCE}.localhost' \
    --wiredTigerCacheSizeGB 0.25

stack import mongo-rs/mongo mongo-rs/mongo/mongo

stack import --no-restart \
  --require '127.0.0.1:27017,127.0.0.2:27017,127.0.0.3:27017' \
  alpine/mongosh:latest mongo-rs/config -- \
  mongosh --host 1.localhost --quiet --eval \
  'rs.initiate({_id:"rs0",members:[
    {_id:0,host:"1.localhost:27017"},
    {_id:1,host:"2.localhost:27017"},
    {_id:2,host:"3.localhost:27017"}
  ]});'

stack import mongo-rs/mongo mongo-rs/config/mongo

stack deploy --stage mongo-rs mongo-rs.microstacks.local
stack scale mongo-rs.microstacks.local/mongo
stack scale mongo-rs.microstacks.local/mongo
stack snap -r mongo-rs.microstacks.local

stack ls -r mongo-rs
stack ps -r mongo-rs.microstacks.local
stack logs mongo-rs.microstacks.local/config/1
```

Open [Compass Web](http://mongo-rs.microstacks.local/) after the configuration
job completes and the primary is elected. Create and read a document through
the replica set.

## Clean Up

```sh
stack kill -r mongo-rs.microstacks.local
stack rm -r mongo-rs
```
