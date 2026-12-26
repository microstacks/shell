// Copyright 2026 Infranet Technologies, PBC
// Author: Ashish Thakwani
// SPDX-License-Identifier: BUSL-1.1
// Change Date: Four years after first public distribution of this version under BUSL-1.1.
// Change License: MPL-2.0 (see LICENSE).

package e2e

import (
	"fmt"
	"os"
	"strings"
	"testing"
	"time"
)

// MongoDB 8.3.16 and later recognize Ubuntu's 7.0.0-* kernel release strings.
const mongoImage = "mongo:8.3.18"

func TestApplicationExamples(t *testing.T) {
	if os.Getenv("MICROSTACKS_E2E_EXAMPLES") != "1" {
		t.Skip("set MICROSTACKS_E2E_EXAMPLES=1 to run image-heavy application examples")
	}

	binary := build(t)
	image := bootstrap(t)
	cluster := provision(t, image)
	prefetch(t, cluster, "caddy:2", "redis:8.8.1", "redis/redisinsight:3.8.0", "haohanyang/compass-web:latest", mongoImage, "alpine/mongosh:latest")
	environment := append(os.Environ(),
		"MICROSTACKS_HOST="+cluster.manager,
		"MICROSTACKS_OVERLAY_IMAGE="+image,
	)

	t.Run("RedisReplicaSet", func(t *testing.T) {
		redisReplicaSet(t, binary, environment, cluster)
	})
	t.Run("RedisCluster", func(t *testing.T) {
		redisCluster(t, binary, environment, cluster)
	})
	t.Run("MongoReplicaSet", func(t *testing.T) {
		mongoReplicaSet(t, binary, environment, cluster)
	})
	t.Run("MongoCluster", func(t *testing.T) {
		mongoCluster(t, binary, environment, cluster)
	})
}

func TestOpenWebUIExample(t *testing.T) {
	if os.Getenv("MICROSTACKS_E2E_OPENWEBUI") != "1" {
		t.Skip("set MICROSTACKS_E2E_OPENWEBUI=1 to run the model-backed Open WebUI example")
	}

	binary := build(t)
	image := bootstrap(t)
	cluster := provision(t, image)
	prefetch(t, cluster, "caddy:2", "ghcr.io/open-webui/open-webui:v0.6.25", "ollama/ollama:0.32.5")
	environment := append(os.Environ(),
		"MICROSTACKS_HOST="+cluster.manager,
		"MICROSTACKS_OVERLAY_IMAGE="+image,
	)
	openwebui(t, binary, environment, cluster)
}

func openwebui(t *testing.T, binary string, environment []string, cluster testbed) {
	t.Helper()
	current := example(t, binary, environment, "open-webui")
	defer current.cleanup()

	current.run.expect(t, time.Minute,
		"map", "caddy:2", current.control,
		"--", "caddy", "reverse-proxy", "--from", ":80", "--to", "127.0.0.1:80")
	current.run.expect(t, 5*time.Minute,
		"mount",
		"--env", "OLLAMA_BASE_URL=http://127.0.0.1:11434",
		"--env", "RAG_EMBEDDING_ENGINE=ollama",
		"--env", "RAG_EMBEDDING_MODEL=qwen2.5:0.5b",
		"ghcr.io/open-webui/open-webui:v0.6.25", current.control+"/")
	current.run.expect(t, 3*time.Minute,
		"import", "--env", "GODEBUG=tlsmlkem=0",
		"ollama/ollama:0.32.5", current.control+"/ollama")
	current.run.expect(t, 3*time.Minute,
		"import", "--no-restart", "--mask", "11434/tcp", "--require", "127.0.0.1:11434",
		"--env", "OLLAMA_HOST=http://127.0.0.1:11434",
		"ollama/ollama:0.32.5", current.control+"/qwen2.5-0.5b",
		"--", "ollama", "pull", "qwen2.5:0.5b")
	current.run.expect(t, time.Minute,
		"import", "./"+current.control+"/ollama", current.control+"/qwen2.5-0.5b/ollama")
	current.stage()
	current.run.expect(t, 15*time.Minute, "snap", "-r", current.domain)
	waitRunning(t, current.run, current.domain, 3)

	webui := container(t, cluster.manager, current.domain, "/", "component", 1)
	address := advertised(t, cluster.managerName, current.domain)
	wait(t, 3*time.Minute, func() (string, error) {
		output, err := command(10*time.Second, "docker", "exec", cluster.managerName,
			"wget", "-qO-", "-T", "3", "--header", "Host: "+current.domain, "http://"+address+"/")
		if err != nil || !strings.Contains(output, "Open WebUI") {
			return output, fmt.Errorf("Open WebUI is not available through ingress: %v", err)
		}
		return output, nil
	})
	eventually(t, cluster.manager, webui, "qwen2.5:0.5b", 5*time.Minute,
		"python", "-c", `from urllib.request import urlopen; print(urlopen("http://127.0.0.1:11434/api/tags", timeout=5).read().decode())`)
	t.Run("GeneratesResponse", func(t *testing.T) {
		output, err := command(100*time.Second, "docker", "-H", cluster.manager, "exec", webui, "python", "-c", `
import json
import urllib.request

request = urllib.request.Request(
    "http://127.0.0.1:11434/api/generate",
    data=json.dumps({
        "model": "qwen2.5:0.5b",
        "prompt": "Say hello.",
        "stream": False,
        "options": {"num_ctx": 512, "num_predict": 16},
    }).encode(),
    headers={"Content-Type": "application/json"},
)
with urllib.request.urlopen(request, timeout=90) as response:
    result = json.load(response)
if not result.get("done") or not result.get("response", "").strip():
    raise RuntimeError(f"Ollama did not generate text: {result}")
print(result["response"])
`)
		if err != nil {
			t.Fatalf("Ollama did not generate text through the virtual endpoint: %v\n%s", err, output)
		}
	})
}

func redisReplicaSet(t *testing.T, binary string, environment []string, cluster testbed) {
	t.Helper()
	current := example(t, binary, environment, "redis-rs")
	defer current.cleanup()

	steps := checks{t: t, run: current.run}
	steps.command("Map Redis replica example router", "map", "caddy:2", current.control, "--", "caddy", "reverse-proxy", "--from", ":80", "--to", "127.0.0.1:80")
	steps.command("Mount Redis replica example UI", "mount", "redis/redisinsight:3.8.0", current.control+"/")
	steps.command("Import Redis replica example Redis", "import", "--env", "N=${INSTANCE#1}", "redis:8.8.1", current.control+"/redis", "--", "redis-server", "${N:+--replicaof}", "${N:+127.0.0.1}", "${N:+6379}")
	steps.command("Link Redis replica example self", "import", "./"+current.control+"/redis", current.control+"/redis/redis")
	current.stage()
	steps.command("Scale Redis replica example instance 2", "scale", current.domain+"/redis")
	steps.command("Scale Redis replica example instance 3", "scale", current.domain+"/redis")
	steps.step("Snap Redis replica example", func(t *testing.T) { current.run.expect(t, 8*time.Minute, "snap", "-r", current.domain) })
	steps.running("Wait for Redis replicas", current.domain, 5)

	redis := container(t, cluster.manager, current.domain, "/redis", "service", 1)
	for _, check := range []struct{ name, address, role string }{
		{"Redis replica example master is instance 1", "127.0.0.1", "master"},
		{"Redis replica example instance 2 follows master", "127.0.0.2", "slave"},
		{"Redis replica example instance 3 follows master", "127.0.0.3", "slave"},
	} {
		steps.step(check.name, func(t *testing.T) {
			eventually(t, cluster.manager, redis, check.role, 2*time.Minute, "redis-cli", "-h", check.address, "ROLE")
		})
	}
	steps.step("Redis replica example writes data to master", func(t *testing.T) {
		contains(t, current.runCommand(t, cluster.manager, redis, "redis-cli", "-h", "127.0.0.1", "SET", "microstacks:alpha", "replicated"), "OK")
	})
	for _, index := range []int{2, 3} {
		steps.step(fmt.Sprintf("Redis replica example reads data from replica %d", index), func(t *testing.T) {
			eventually(t, cluster.manager, redis, "replicated", 2*time.Minute, "redis-cli", "-h", fmt.Sprintf("127.0.0.%d", index), "GET", "microstacks:alpha")
		})
	}
}

func redisCluster(t *testing.T, binary string, environment []string, cluster testbed) {
	t.Helper()
	current := example(t, binary, environment, "redis-cluster")
	defer current.cleanup()

	steps := checks{t: t, run: current.run}
	steps.command("Map Redis cluster example router", "map", "caddy:2", current.control, "--", "caddy", "reverse-proxy", "--from", ":80", "--to", "127.0.0.1:80")
	steps.command("Mount Redis cluster example UI", "mount", "--env", "RI_REDIS_HOST=127.0.0.1", "--env", "RI_REDIS_PORT=6379", "redis/redisinsight:3.8.0", current.control+"/")
	steps.command("Import Redis cluster example Redis", "import", "--endpoint", "16379/tcp", "redis:8.8.1", current.control+"/redis", "--", "redis-server", "--cluster-enabled", "yes", "--appendonly", "yes", "--cluster-announce-ip", "${BIND_ADDR}")
	steps.command("Link Redis cluster example self", "import", "./"+current.control+"/redis", current.control+"/redis/redis")
	var endpoints []string
	for index := 1; index <= 6; index++ {
		endpoints = append(endpoints, fmt.Sprintf("127.0.0.%d:6379", index))
	}
	config := []string{"mount", "--no-restart", "--require", strings.Join(endpoints, ","), "redis:8.8.1", current.control + "/config", "--", "redis-cli", "--cluster", "create"}
	config = append(config, endpoints...)
	config = append(config, "--cluster-replicas", "1", "--cluster-yes")
	steps.command("Mount Redis cluster example config", config...)
	steps.command("Link Redis cluster example config to Redis", "import", "./"+current.control+"/redis", current.control+"/config/redis")
	current.stage()
	for index := 2; index <= 6; index++ {
		steps.command(fmt.Sprintf("Scale Redis cluster example instance %d", index), "scale", current.domain+"/redis")
	}
	steps.step("Snap Redis cluster example", func(t *testing.T) { current.run.expect(t, 10*time.Minute, "snap", "-r", current.domain) })
	steps.running("Wait for Redis cluster vectors", current.domain, 8)

	redis := container(t, cluster.manager, current.domain, "/redis", "service", 1)
	steps.step("Redis Cluster config completes successfully", func(t *testing.T) {
		completed(t, cluster.manager, current.domain, "/config")
	})
	steps.step("Redis cluster example reaches cluster ok", func(t *testing.T) {
		eventually(t, cluster.manager, redis, "cluster_state:ok", 2*time.Minute, "redis-cli", "-c", "-h", "127.0.0.1", "cluster", "info")
	})
	steps.step("Redis cluster example writes and reads routed data", func(t *testing.T) {
		const data = `set -e
for key in $(seq 1 90); do
    [ "$(redis-cli -c -h 127.0.0.1 SET "alpha:$key" "cluster-value-$key")" = OK ]
done
redis-cli -c -h 127.0.0.1 GET alpha:90`
		eventually(t, cluster.manager, redis, "cluster-value-90", 2*time.Minute, "sh", "-c", data)
	})
	steps.step("Redis cluster example distributes data across masters", func(t *testing.T) {
		const distribution = `set -e
masters=0
for index in $(seq 1 6); do
    host=127.0.0.$index
    if [ "$(redis-cli -h "$host" ROLE | head -n 1)" = master ] && [ "$(redis-cli -h "$host" DBSIZE)" -gt 0 ]; then
        masters=$((masters + 1))
    fi
done
[ "$masters" -ge 2 ] && echo "masters-with-data=$masters"`
		eventually(t, cluster.manager, redis, "masters-with-data=", time.Minute, "sh", "-c", distribution)
	})
}

func mongoReplicaSet(t *testing.T, binary string, environment []string, cluster testbed) {
	t.Helper()
	current := example(t, binary, environment, "mongo-rs")
	defer current.cleanup()
	defer current.mongoDiagnostics(cluster.manager)
	steps := checks{t: t, run: current.run}

	current.run.expect(t, time.Minute, "map", "caddy:2", current.control, "--", "caddy", "reverse-proxy", "--from", ":80", "--to", "127.0.0.1:80")
	current.run.expect(t, 5*time.Minute, "mount", "--require", "127.0.0.1:27017", "--env", "CW_MONGO_URI=mongodb://1.localhost:27017,2.localhost:27017,3.localhost:27017/?replicaSet=rs0", "haohanyang/compass-web", current.control+"/")
	current.run.expect(t, 3*time.Minute, "import", mongoImage, current.control+"/mongo", "--", "mongod", "--replSet", "rs0", "--bind_ip", "${INSTANCE}.localhost", "--wiredTigerCacheSizeGB", "0.25")
	current.run.expect(t, time.Minute, "import", "./"+current.control+"/mongo", current.control+"/mongo/mongo")
	const init = `rs.initiate({_id:"rs0",members:[{_id:0,host:"1.localhost:27017"},{_id:1,host:"2.localhost:27017"},{_id:2,host:"3.localhost:27017"}]});`
	steps.command("Import Mongo replica example config", "import", "--no-restart", "--require", "127.0.0.1:27017,127.0.0.2:27017,127.0.0.3:27017", "alpine/mongosh:latest", current.control+"/config", "--", "mongosh", "--host", "1.localhost", "--quiet", "--eval", init)
	steps.command("Link Mongo replica example config to MongoDB", "import", "./"+current.control+"/mongo", current.control+"/config/mongo")
	current.stage()
	current.run.expect(t, 2*time.Minute, "scale", current.domain+"/mongo")
	current.run.expect(t, 2*time.Minute, "scale", current.domain+"/mongo")
	current.run.expect(t, 10*time.Minute, "snap", "-r", current.domain)
	waitRunning(t, current.run, current.domain, 5)

	mongo := container(t, cluster.manager, current.domain, "/mongo", "service", 1)
	const replica = "mongodb://1.localhost:27017,2.localhost:27017,3.localhost:27017/?replicaSet=rs0"
	steps.step("Mongo replica config completes successfully", func(t *testing.T) {
		completed(t, cluster.manager, current.domain, "/config")
	})
	steps.step("Mongo replica example reaches healthy set", func(t *testing.T) {
		eventually(t, cluster.manager, mongo, "replica-members-ready", 3*time.Minute, "mongosh", replica, "--quiet", "--eval", `const states=rs.status().members.map(m=>m.stateStr);if(states.filter(s=>s==='SECONDARY').length===2&&states.includes('PRIMARY')) print('replica-members-ready');`)
	})
	write := `db=db.getSiblingDB('alpha');db.data.updateOne({_id:'microstacks'},{$set:{value:'replicated'}},{upsert:true,writeConcern:{w:'majority'}});print('write-ready')`
	steps.step("Mongo replica example writes data to primary", func(t *testing.T) {
		eventually(t, cluster.manager, mongo, "write-ready", 2*time.Minute, "mongosh", replica, "--quiet", "--eval", write)
	})
	read := `db.getMongo().setReadPref('secondaryPreferred');print(db.getSiblingDB('alpha').data.findOne({_id:'microstacks'}).value)`
	for _, index := range []int{2, 3} {
		steps.step(fmt.Sprintf("Mongo replica example reads data from secondary %d", index), func(t *testing.T) {
			address := fmt.Sprintf("mongodb://%d.localhost:27017/?directConnection=true", index)
			eventually(t, cluster.manager, mongo, "replicated", 2*time.Minute, "mongosh", address, "--quiet", "--eval", read)
		})
	}
}

func completed(t *testing.T, manager, mapping, path string) {
	t.Helper()
	services := strings.Fields(dock(t, time.Minute, "-H", manager, "service", "ls", "-q", "--filter", "label=com.microstacks.vector.map="+mapping, "--filter", "label=com.microstacks.block.path="+path))
	if len(services) != 1 {
		t.Fatalf("expected one configuration service at %s, got %v", path, services)
	}
	wait(t, 3*time.Minute, func() (string, error) {
		output, err := command(10*time.Second, "docker", "-H", manager, "service", "ps", "--no-trunc", "--format", "{{.CurrentState}} {{.Error}}", services[0])
		if err != nil || !strings.HasPrefix(strings.TrimSpace(output), "Complete") {
			return output, fmt.Errorf("configuration task did not complete: %v", err)
		}
		return output, nil
	})
}

func mongoCluster(t *testing.T, binary string, environment []string, cluster testbed) {
	t.Helper()
	current := example(t, binary, environment, "mongo-cluster")
	defer current.cleanup()
	defer current.mongoDiagnostics(cluster.manager)
	steps := checks{t: t, run: current.run}

	current.run.expect(t, time.Minute, "map", "caddy:2", current.control, "--", "caddy", "reverse-proxy", "--from", ":80", "--to", "127.0.0.1:80")
	current.run.expect(t, 5*time.Minute, "mount", "--require", "127.0.0.1:27017", "--env", "CW_MONGO_URI=mongodb://127.0.0.1:27017", "--http-port", "8080", "haohanyang/compass-web", current.control+"/")
	current.run.expect(t, 3*time.Minute, "import", "--require", "127.0.0.1:27019,127.0.0.2:27019,127.0.0.3:27019", "--require", "127.0.0.1:27018,127.0.0.2:27018", "--require", "127.0.0.1:27028,127.0.0.2:27028", mongoImage, current.control+"/query", "--", "mongos", "--configdb", "cfg/1.localhost:27019,2.localhost:27019,3.localhost:27019", "--bind_ip", "${INSTANCE}.localhost")
	current.run.expect(t, 3*time.Minute, "import", "--require", "127.0.0.1:27018,127.0.0.2:27018", "--require", "127.0.0.1:27028,127.0.0.2:27028", "--mask", "27017/tcp", "--endpoint", "27019/tcp", mongoImage, current.control+"/query/config", "--", "mongod", "--configsvr", "--replSet", "cfg", "--bind_ip", "${INSTANCE}.localhost", "--wiredTigerCacheSizeGB", "0.25")
	current.run.expect(t, 3*time.Minute, "import", "--mask", "27017/tcp", "--endpoint", "27018/tcp", mongoImage, current.control+"/query/shard0", "--", "mongod", "--shardsvr", "--replSet", "shard0", "--bind_ip", "${INSTANCE}.localhost", "--wiredTigerCacheSizeGB", "0.25")
	current.run.expect(t, 3*time.Minute, "import", "--mask", "27017/tcp", "--endpoint", "27028/tcp", mongoImage, current.control+"/query/shard1", "--", "mongod", "--shardsvr", "--replSet", "shard1", "--bind_ip", "${INSTANCE}.localhost", "--port", "27028", "--wiredTigerCacheSizeGB", "0.25")
	current.run.expect(t, 5*time.Minute, "import", "--no-restart", "--require", "127.0.0.1:27019,127.0.0.2:27019,127.0.0.3:27019", "--require", "127.0.0.1:27018,127.0.0.2:27018", "--require", "127.0.0.1:27028,127.0.0.2:27028", "alpine/mongosh:latest", current.control+"/init", "--", "mongosh", "--nodb", "--quiet", "--eval", mongoInit())
	current.run.expect(t, 5*time.Minute, "import", "--no-restart", "--require", "127.0.0.1:27017", "--require", "127.0.0.1:27018,127.0.0.2:27018", "--require", "127.0.0.1:27028,127.0.0.2:27028", "alpine/mongosh:latest", current.control+"/config", "--", "mongosh", "--host", "127.0.0.1:27017", "--quiet", "--eval", mongoConfig())
	current.run.expect(t, time.Minute, "import", "./"+current.control+"/query", current.control+"/query/query", current.control+"/config/")
	current.run.expect(t, time.Minute, "import", "./"+current.control+"/query/config", current.control+"/query/config/config", current.control+"/query/shard0/config", current.control+"/query/shard1/config", current.control+"/init/")
	current.run.expect(t, time.Minute, "import", "./"+current.control+"/query/shard0", current.control+"/init/", current.control+"/config/", current.control+"/query/config/shard0", current.control+"/query/shard0/shard0")
	current.run.expect(t, time.Minute, "import", "./"+current.control+"/query/shard1", current.control+"/init/", current.control+"/config/", current.control+"/query/config/shard1", current.control+"/query/shard1/shard1")
	current.stage()
	for index := 2; index <= 3; index++ {
		current.run.expect(t, 2*time.Minute, "scale", current.domain+"/query/config")
	}
	current.run.expect(t, 2*time.Minute, "scale", current.domain+"/query/shard0")
	current.run.expect(t, 2*time.Minute, "scale", current.domain+"/query/shard1")
	current.run.expect(t, 15*time.Minute, "snap", "-r", current.domain)
	waitRunning(t, current.run, current.domain, 10)

	query := container(t, cluster.manager, current.domain, "/query", "service", 1)
	eventually(t, cluster.manager, query, "init-ready", 5*time.Minute, "mongosh", "--nodb", "--quiet", "--eval", mongoInit())
	eventually(t, cluster.manager, query, "config-ready", 5*time.Minute, "mongosh", "--host", "127.0.0.1:27017", "--quiet", "--eval", mongoConfig())
	for _, shard := range []string{"shard0", "shard1"} {
		steps.step("Mongo cluster example lists "+shard, func(t *testing.T) {
			eventually(t, cluster.manager, query, shard, time.Minute, "mongosh", "--host", "127.0.0.1:27017", "--quiet", "--eval", `print(db.adminCommand({listShards:1}).shards.map(s=>s._id).sort().join(','))`)
		})
	}
	steps.step("Mongo cluster example writes data through mongos and verifies sharding", func(t *testing.T) {
		eventually(t, cluster.manager, query, "shards-with-data=shard0,shard1", 3*time.Minute, "mongosh", "--host", "127.0.0.1:27017", "--quiet", "--eval", mongoData())
	})
}

func mongoData() string {
	return `const expected = ["shard0", "shard1"];
const seen = {};
for (let i = 0; i < 12; i++) {
	const name = "alpha_shard_" + i;
	const collection = db.getSiblingDB(name).items;
	collection.updateOne({_id:"doc"}, {$set:{value:name}}, {upsert:true,writeConcern:{w:"majority"}});
	const document = collection.findOne({_id:"doc"});
	if (!document || document.value !== name) { throw new Error("mongos write/read failed for " + name); }
	const metadata = db.getSiblingDB("config").databases.findOne({_id:name});
	if (metadata && expected.includes(metadata.primary)) { seen[metadata.primary] = name; }
	if (seen.shard0 && seen.shard1) { break; }
}
for (const shard of expected) {
	const name = seen[shard];
	if (!name) { throw new Error("no database assigned to " + shard + ": " + JSON.stringify(seen)); }
	const port = shard === "shard0" ? 27018 : 27028;
	const uri = "mongodb://127.0.0.1:" + port + "/?directConnection=true&readPreference=secondaryPreferred";
	const document = new Mongo(uri).getDB(name).items.findOne({_id:"doc"});
	if (!document || document.value !== name) { throw new Error("direct shard read failed for " + shard); }
}
print("shards-with-data=" + expected.join(","));`
}

func mongoInit() string {
	return `function initiate(address, config) {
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
print("init-ready");`
}

func mongoConfig() string {
	return `function waitForPrimary(port) {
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
print("config-ready");`
}

type application struct {
	t       *testing.T
	run     runner
	control string
	domain  string
}

func example(t *testing.T, binary string, environment []string, name string) application {
	return application{
		t:       t,
		run:     runner{binary: binary, directory: t.TempDir(), environment: environment},
		control: name,
		domain:  fmt.Sprintf("%s-%d.microstacks.local", name, time.Now().UnixNano()),
	}
}

func (current application) stage() {
	current.run.expect(current.t, 5*time.Minute, "deploy", "--stage", current.control, current.domain)
}

func (current application) cleanup() {
	_, _ = current.run.execute(3*time.Minute, "kill", "-r", current.domain)
	_, _ = current.run.execute(time.Minute, "rm", "-r", current.control)
}

func (current application) mongoDiagnostics(manager string) {
	if !current.t.Failed() {
		return
	}
	ids, err := command(10*time.Second, "docker", "-H", manager, "ps", "-aq",
		"--filter", "label=com.microstacks.vector.map="+current.domain, "--filter", "ancestor="+mongoImage)
	if err != nil {
		current.t.Logf("list MongoDB containers: %v: %s", err, ids)
		return
	}
	for index, id := range strings.Fields(ids) {
		if index == 10 {
			break
		}
		status, _ := command(5*time.Second, "docker", "-H", manager, "inspect", "-f", "{{.Name}}: status={{.State.Status}} exit={{.State.ExitCode}} oom={{.State.OOMKilled}} error={{.State.Error}}", id)
		logs, err := command(5*time.Second, "docker", "-H", manager, "logs", "--tail", "20", id)
		current.t.Logf("MongoDB container %s %s (logs: %v):\n%s", id, strings.TrimSpace(status), err, logs)
	}
}

func (current application) runCommand(t *testing.T, manager, container string, arguments ...string) string {
	t.Helper()
	output, err := command(time.Minute, "docker", append([]string{"-H", manager, "exec", container}, arguments...)...)
	if err != nil {
		t.Fatalf("docker exec %s: %v\n%s", strings.Join(arguments, " "), err, output)
	}
	return output
}

func eventually(t *testing.T, manager, container, expected string, timeout time.Duration, arguments ...string) string {
	t.Helper()
	return wait(t, timeout, func() (string, error) {
		output, err := command(2*time.Minute, "docker", append([]string{"-H", manager, "exec", container}, arguments...)...)
		if err != nil || expected != "" && !strings.Contains(output, expected) {
			return output, fmt.Errorf("command has not produced %q", expected)
		}
		return output, nil
	})
}
