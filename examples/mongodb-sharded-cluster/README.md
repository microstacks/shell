<!-- Copyright 2026 Infranet Technologies, PBC; Author: Ashish Thakwani
SPDX-License-Identifier: BUSL-1.1
Change Date: Four years after first public distribution of this version under BUSL-1.1.
Change License: MPL-2.0 (see ../../LICENSE). -->

# MongoDB Sharded Cluster

Run one query router (`mongos`), three config servers, and two shards with
two members each. The configuration jobs initialize the replica sets and then
register the shards. Compass Web queries MongoDB through `127.0.0.1:27017`.

## Define

Run in a fresh working directory. This example starts several database
processes on the same host.

```sh
stack map caddy:2 mongo-cluster -- \
  caddy reverse-proxy --from :80 --to 127.0.0.1:80

stack mount --require 127.0.0.1:27017 --http-port 8080 \
  --env CW_MONGO_URI=mongodb://127.0.0.1:27017 \
  haohanyang/compass-web:latest mongo-cluster/

stack import \
  --require '127.0.0.1:27019,127.0.0.2:27019,127.0.0.3:27019' \
  --require '127.0.0.1:27018,127.0.0.2:27018' \
  --require '127.0.0.1:27028,127.0.0.2:27028' \
  mongo:8.3.7 mongo-cluster/query -- \
  mongos --configdb cfg/1.localhost:27019,2.localhost:27019,3.localhost:27019 \
    --bind_ip '${INSTANCE}.localhost'

stack import \
  --require '127.0.0.1:27018,127.0.0.2:27018' \
  --require '127.0.0.1:27028,127.0.0.2:27028' \
  --mask 27017/tcp --endpoint 27019/tcp \
  mongo:8.3.7 mongo-cluster/query/config -- \
  mongod --configsvr --replSet cfg --bind_ip '${INSTANCE}.localhost' \
    --wiredTigerCacheSizeGB 0.25

stack import --mask 27017/tcp --endpoint 27018/tcp \
  mongo:8.3.7 mongo-cluster/query/shard0 -- \
  mongod --shardsvr --replSet shard0 --bind_ip '${INSTANCE}.localhost' \
    --wiredTigerCacheSizeGB 0.25

stack import --mask 27017/tcp --endpoint 27028/tcp \
  mongo:8.3.7 mongo-cluster/query/shard1 -- \
  mongod --shardsvr --replSet shard1 --bind_ip '${INSTANCE}.localhost' \
    --port 27028 --wiredTigerCacheSizeGB 0.25
```

Add the one-shot setup jobs. The first waits for the replica members and
initializes their sets. The second waits for the shard primaries and
registers them with `mongos`.

```sh
stack import --no-restart \
  --require '127.0.0.1:27019,127.0.0.2:27019,127.0.0.3:27019' \
  --require '127.0.0.1:27018,127.0.0.2:27018' \
  --require '127.0.0.1:27028,127.0.0.2:27028' \
  alpine/mongosh:latest mongo-cluster/init -- \
  mongosh --nodb --quiet --eval \
  'function initiate(address, config) {
     let last;
     for (let attempt = 0; attempt < 60; attempt++) {
       try {
         const result = new Mongo(address).getDB("admin").runCommand({replSetInitiate:config});
         if (result.ok || result.codeName === "AlreadyInitialized") { return; }
         last = JSON.stringify(result);
       } catch (error) {
         if (error.codeName === "AlreadyInitialized" || error.code === 23) { return; }
         last = error.message;
       }
       sleep(1000);
     }
     throw new Error("unable to initiate replica set at " + address + ": " + last);
   }
   initiate("127.0.0.1:27019", {_id:"cfg",configsvr:true,members:[{_id:0,host:"1.localhost:27019"},{_id:1,host:"2.localhost:27019"},{_id:2,host:"3.localhost:27019"}]});
   initiate("127.0.0.1:27018", {_id:"shard0",members:[{_id:0,host:"1.localhost:27018"},{_id:1,host:"2.localhost:27018"}]});
   initiate("127.0.0.1:27028", {_id:"shard1",members:[{_id:0,host:"1.localhost:27028"},{_id:1,host:"2.localhost:27028"}]});
   print("init-ready");'

stack import --no-restart \
  --require 127.0.0.1:27017 \
  --require '127.0.0.1:27018,127.0.0.2:27018' \
  --require '127.0.0.1:27028,127.0.0.2:27028' \
  alpine/mongosh:latest mongo-cluster/config -- \
  mongosh --host 127.0.0.1:27017 --quiet --eval \
  'function waitForPrimary(port) {
     const members = ["127.0.0.1:" + port, "127.0.0.2:" + port];
     for (let attempt = 0; attempt < 60; attempt++) {
       for (const member of members) {
         try {
           const admin = new Mongo("mongodb://" + member + "/?directConnection=true&serverSelectionTimeoutMS=1000").getDB("admin");
           if (admin.runCommand({hello:1}).isWritablePrimary) { return; }
         } catch (_) {}
       }
       sleep(1000);
     }
     throw new Error("replica set has no primary among " + members.join(", "));
   }
   function addShard(name, address) {
     for (let attempt = 0; attempt < 12; attempt++) {
       try {
         const listed = db.adminCommand({listShards:1});
         if (listed.ok && listed.shards.some(shard => shard._id === name)) { return; }
         const result = db.adminCommand({addShard:address,maxTimeMS:5000});
         if (result.ok) { return; }
       } catch (_) {}
       sleep(1000);
     }
     throw new Error("unable to add shard " + address);
   }
   waitForPrimary(27018);
   waitForPrimary(27028);
   addShard("shard0", "shard0/1.localhost:27018,2.localhost:27018");
   addShard("shard1", "shard1/1.localhost:27028,2.localhost:27028");
   print("config-ready");'
```

Link each block to the dependencies it needs, including the peer links used
by replica set members:

```sh
stack import mongo-cluster/query \
  mongo-cluster/query/query mongo-cluster/config/

stack import mongo-cluster/query/config \
  mongo-cluster/query/config/config \
  mongo-cluster/query/shard0/config \
  mongo-cluster/query/shard1/config \
  mongo-cluster/init/

stack import mongo-cluster/query/shard0 \
  mongo-cluster/init/ \
  mongo-cluster/config/ \
  mongo-cluster/query/config/shard0 \
  mongo-cluster/query/shard0/shard0

stack import mongo-cluster/query/shard1 \
  mongo-cluster/init/ \
  mongo-cluster/config/ \
  mongo-cluster/query/config/shard1 \
  mongo-cluster/query/shard1/shard1
```

## Deploy

```sh
stack ls -r mongo-cluster
stack deploy --stage mongo-cluster mongo-cluster.microstacks.local
stack scale mongo-cluster.microstacks.local/query/config
stack scale mongo-cluster.microstacks.local/query/config
stack scale mongo-cluster.microstacks.local/query/shard0
stack scale mongo-cluster.microstacks.local/query/shard1
stack snap -r mongo-cluster.microstacks.local

stack ps -r mongo-cluster.microstacks.local
stack logs mongo-cluster.microstacks.local/init/1
stack logs mongo-cluster.microstacks.local/config/1
```

The job logs should report `init-ready` and `config-ready`. Then open
[Compass Web](http://mongo-cluster.microstacks.local/) and create and read a
document through the query router.

## Clean Up

```sh
stack kill -r mongo-cluster.microstacks.local
stack rm -r mongo-cluster
```
