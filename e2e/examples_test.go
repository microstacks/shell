// Copyright 2026 Infranet, PBC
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

func TestApplicationExamples(t *testing.T) {
	if os.Getenv("MICROSTACKS_E2E_EXAMPLES") != "1" {
		t.Skip("set MICROSTACKS_E2E_EXAMPLES=1 to run image-heavy application examples")
	}

	binary := build(t)
	image := bootstrap(t)
	cluster := provision(t, image)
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
		"map",
		"--arguments=--providers.docker=true",
		"--label", "traefik.http.routers.default.rule=PathPrefix(`/`)",
		"--label", "traefik.http.services.default.loadbalancer.server.url=http://127.0.0.1:80",
		"traefik:v3.4", current.control)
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
		"ollama/ollama:0.32.5", current.control+"/qwen2.5-0.5b",
		"--", "ollama", "pull", "qwen2.5:0.5b")
	current.run.expect(t, time.Minute,
		"import", current.control+"/ollama", current.control+"/qwen2.5-0.5b/ollama")
	current.stage()
	current.run.expect(t, 15*time.Minute, "snap", "-r", current.domain)
	waitRunning(t, current.run, current.domain, 3)

	router := container(t, cluster.manager, current.domain, current.domain, "gateway", 1)
	ollama := container(t, cluster.manager, current.domain, "/ollama", "service", 1)
	wait(t, 3*time.Minute, func() (string, error) {
		output, err := command(30*time.Second, "docker", "-H", cluster.manager, "exec", router, "sh", "-c", probe("/"))
		if err != nil || !strings.Contains(output, "Open WebUI") {
			return output, fmt.Errorf("Open WebUI is not available through its router: %v", err)
		}
		return output, nil
	})
	eventually(t, cluster.manager, ollama, "qwen2.5", 5*time.Minute, "ollama", "list")
}

func redisReplicaSet(t *testing.T, binary string, environment []string, cluster testbed) {
	t.Helper()
	current := example(t, binary, environment, "redis-rs")
	defer current.cleanup()

	current.run.expect(t, time.Minute, "map", "caddy:2", current.control, "--", "caddy", "reverse-proxy", "--from", ":80", "--to", "127.0.0.1:80")
	current.run.expect(t, 3*time.Minute, "mount", "redis/redisinsight:3.8.0", current.control+"/")
	current.run.expect(t, 2*time.Minute, "import", "--env", "N=${INSTANCE#1}", "redis:8.8.1", current.control+"/redis", "--", "redis-server", "${N:+--replicaof}", "${N:+127.0.0.1}", "${N:+6379}")
	current.run.expect(t, time.Minute, "import", current.control+"/redis", current.control+"/redis/redis")
	current.stage()
	current.run.expect(t, 2*time.Minute, "scale", current.domain+"/redis")
	current.run.expect(t, 2*time.Minute, "scale", current.domain+"/redis")
	current.run.expect(t, 8*time.Minute, "snap", "-r", current.domain)
	waitRunning(t, current.run, current.domain, 5)

	redis := container(t, cluster.manager, current.domain, "/redis", "service", 1)
	eventually(t, cluster.manager, redis, "master", 2*time.Minute, "redis-cli", "-h", "127.0.0.1", "ROLE")
	eventually(t, cluster.manager, redis, "slave", 2*time.Minute, "redis-cli", "-h", "127.0.0.2", "ROLE")
	eventually(t, cluster.manager, redis, "slave", 2*time.Minute, "redis-cli", "-h", "127.0.0.3", "ROLE")
	current.runCommand(t, cluster.manager, redis, "redis-cli", "-h", "127.0.0.1", "SET", "microstacks:alpha", "replicated")
	eventually(t, cluster.manager, redis, "replicated", 2*time.Minute, "redis-cli", "-h", "127.0.0.2", "GET", "microstacks:alpha")
	eventually(t, cluster.manager, redis, "replicated", 2*time.Minute, "redis-cli", "-h", "127.0.0.3", "GET", "microstacks:alpha")
}

func redisCluster(t *testing.T, binary string, environment []string, cluster testbed) {
	t.Helper()
	current := example(t, binary, environment, "redis-cluster")
	defer current.cleanup()

	current.run.expect(t, time.Minute, "map", "caddy:2", current.control, "--", "caddy", "reverse-proxy", "--from", ":80", "--to", "127.0.0.1:80")
	current.run.expect(t, 3*time.Minute, "mount", "--env", "RI_REDIS_HOST=127.0.0.1", "--env", "RI_REDIS_PORT=6379", "redis/redisinsight:3.8.0", current.control+"/")
	current.run.expect(t, 2*time.Minute, "import", "--endpoint", "16379/tcp", "redis:8.8.1", current.control+"/redis", "--", "redis-server", "--cluster-enabled", "yes", "--appendonly", "yes", "--cluster-announce-ip", "${BIND_ADDR}")
	current.run.expect(t, time.Minute, "import", current.control+"/redis", current.control+"/redis/redis")
	current.stage()
	for index := 2; index <= 6; index++ {
		current.run.expect(t, 2*time.Minute, "scale", current.domain+"/redis")
	}
	current.run.expect(t, 10*time.Minute, "snap", "-r", current.domain)
	waitRunning(t, current.run, current.domain, 8)

	redis := container(t, cluster.manager, current.domain, "/redis", "service", 1)
	arguments := []string{"redis-cli", "--cluster", "create"}
	for index := 1; index <= 6; index++ {
		arguments = append(arguments, fmt.Sprintf("127.0.0.%d:6379", index))
	}
	arguments = append(arguments, "--cluster-replicas", "1", "--cluster-yes")
	eventually(t, cluster.manager, redis, "All 16384 slots covered", 3*time.Minute, arguments...)
	eventually(t, cluster.manager, redis, "cluster_state:ok", 2*time.Minute, "redis-cli", "-c", "-h", "127.0.0.1", "cluster", "info")
	current.runCommand(t, cluster.manager, redis, "redis-cli", "-c", "-h", "127.0.0.1", "SET", "microstacks:cluster", "distributed")
	eventually(t, cluster.manager, redis, "distributed", time.Minute, "redis-cli", "-c", "-h", "127.0.0.1", "GET", "microstacks:cluster")
}

func mongoReplicaSet(t *testing.T, binary string, environment []string, cluster testbed) {
	t.Helper()
	current := example(t, binary, environment, "mongo-rs")
	defer current.cleanup()

	current.run.expect(t, time.Minute, "map", "caddy:2", current.control, "--", "caddy", "reverse-proxy", "--from", ":80", "--to", "127.0.0.1:80")
	current.run.expect(t, 5*time.Minute, "mount", "--require", "127.0.0.1:27017", "--env", "CW_MONGO_URI=mongodb://1.localhost:27017,2.localhost:27017,3.localhost:27017/?replicaSet=rs0", "haohanyang/compass-web", current.control+"/")
	current.run.expect(t, 3*time.Minute, "import", "mongo:8.3.7", current.control+"/mongo", "--", "mongod", "--replSet", "rs0", "--bind_ip", "${INSTANCE}.localhost", "--wiredTigerCacheSizeGB", "0.25")
	current.run.expect(t, time.Minute, "import", current.control+"/mongo", current.control+"/mongo/mongo")
	current.stage()
	current.run.expect(t, 2*time.Minute, "scale", current.domain+"/mongo")
	current.run.expect(t, 2*time.Minute, "scale", current.domain+"/mongo")
	current.run.expect(t, 10*time.Minute, "snap", "-r", current.domain)
	waitRunning(t, current.run, current.domain, 5)

	mongo := container(t, cluster.manager, current.domain, "/mongo", "service", 1)
	init := `rs.initiate({_id:"rs0",members:[{_id:0,host:"1.localhost:27017"},{_id:1,host:"2.localhost:27017"},{_id:2,host:"3.localhost:27017"}]}); while (!db.hello().isWritablePrimary) { sleep(500); }; print("replica-ready")`
	eventually(t, cluster.manager, mongo, "replica-ready", 3*time.Minute, "mongosh", "--host", "1.localhost", "--quiet", "--eval", init)
	eventually(t, cluster.manager, mongo, "SECONDARY", 3*time.Minute, "mongosh", "--host", "1.localhost", "--quiet", "--eval", `print(rs.status().members.map(m => m.stateStr).join(','))`)
	write := `db=db.getSiblingDB('alpha');db.data.updateOne({_id:'microstacks'},{$set:{value:'replicated'}},{upsert:true,writeConcern:{w:'majority'}});print('write-ready')`
	eventually(t, cluster.manager, mongo, "write-ready", 2*time.Minute, "mongosh", "--host", "1.localhost", "--quiet", "--eval", write)
	read := `db.getMongo().setReadPref('secondaryPreferred');print(db.getSiblingDB('alpha').data.findOne({_id:'microstacks'}).value)`
	eventually(t, cluster.manager, mongo, "replicated", 2*time.Minute, "mongosh", "--host", "2.localhost", "--quiet", "--eval", read)
}

func mongoCluster(t *testing.T, binary string, environment []string, cluster testbed) {
	t.Helper()
	current := example(t, binary, environment, "mongo-cluster")
	defer current.cleanup()

	current.run.expect(t, time.Minute, "map", "caddy:2", current.control, "--", "caddy", "reverse-proxy", "--from", ":80", "--to", "127.0.0.1:80")
	current.run.expect(t, 5*time.Minute, "mount", "--require", "127.0.0.1:27017", "--env", "CW_MONGO_URI=mongodb://127.0.0.1:27017", "--http-port", "8080", "haohanyang/compass-web", current.control+"/")
	current.run.expect(t, 3*time.Minute, "import", "--require", "127.0.0.1:27019,127.0.0.2:27019,127.0.0.3:27019", "--require", "127.0.0.1:27018,127.0.0.2:27018", "--require", "127.0.0.1:27028,127.0.0.2:27028", "mongo:8.3.7", current.control+"/query", "--", "mongos", "--configdb", "cfg/1.localhost:27019,2.localhost:27019,3.localhost:27019", "--bind_ip", "${INSTANCE}.localhost")
	current.run.expect(t, 3*time.Minute, "import", "--require", "127.0.0.1:27018,127.0.0.2:27018", "--require", "127.0.0.1:27028,127.0.0.2:27028", "--mask", "27017/tcp", "--endpoint", "27019/tcp", "mongo:8.3.7", current.control+"/query/config", "--", "mongod", "--configsvr", "--replSet", "cfg", "--bind_ip", "${INSTANCE}.localhost", "--wiredTigerCacheSizeGB", "0.25")
	current.run.expect(t, 3*time.Minute, "import", "--mask", "27017/tcp", "--endpoint", "27018/tcp", "mongo:8.3.7", current.control+"/query/shard0", "--", "mongod", "--shardsvr", "--replSet", "shard0", "--bind_ip", "${INSTANCE}.localhost", "--wiredTigerCacheSizeGB", "0.25")
	current.run.expect(t, 3*time.Minute, "import", "--mask", "27017/tcp", "--endpoint", "27028/tcp", "mongo:8.3.7", current.control+"/query/shard1", "--", "mongod", "--shardsvr", "--replSet", "shard1", "--bind_ip", "${INSTANCE}.localhost", "--port", "27028", "--wiredTigerCacheSizeGB", "0.25")
	current.run.expect(t, 5*time.Minute, "import", "--no-restart", "--require", "127.0.0.1:27019,127.0.0.2:27019,127.0.0.3:27019", "--require", "127.0.0.1:27018,127.0.0.2:27018", "--require", "127.0.0.1:27028,127.0.0.2:27028", "alpine/mongosh:latest", current.control+"/init", "--", "mongosh", "--nodb", "--quiet", "--eval", mongoInit())
	current.run.expect(t, 5*time.Minute, "import", "--no-restart", "--require", "127.0.0.1:27017", "--require", "127.0.0.1:27018,127.0.0.2:27018", "--require", "127.0.0.1:27028,127.0.0.2:27028", "alpine/mongosh:latest", current.control+"/config", "--", "mongosh", "--host", "127.0.0.1:27017", "--quiet", "--eval", mongoConfig())
	current.run.expect(t, time.Minute, "import", current.control+"/query", current.control+"/query/query", current.control+"/config/")
	current.run.expect(t, time.Minute, "import", current.control+"/query/config", current.control+"/query/config/config", current.control+"/query/shard0/config", current.control+"/query/shard1/config", current.control+"/init/")
	current.run.expect(t, time.Minute, "import", current.control+"/query/shard0", current.control+"/init/", current.control+"/config/", current.control+"/query/config/shard0", current.control+"/query/shard0/shard0")
	current.run.expect(t, time.Minute, "import", current.control+"/query/shard1", current.control+"/init/", current.control+"/config/", current.control+"/query/config/shard1", current.control+"/query/shard1/shard1")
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
	eventually(t, cluster.manager, query, "shard0,shard1", 5*time.Minute, "mongosh", "--host", "127.0.0.1:27017", "--quiet", "--eval", `print(db.adminCommand({listShards:1}).shards.map(s=>s._id).sort().join(','))`)
	data := `db=db.getSiblingDB('alpha');db.data.insertMany(Array.from({length:100},(_,i)=>({key:i,value:'distributed'})));print(db.data.countDocuments({value:'distributed'}))`
	eventually(t, cluster.manager, query, "100", 3*time.Minute, "mongosh", "--host", "127.0.0.1:27017", "--quiet", "--eval", data)
}

func mongoInit() string {
	return `function initiate(address, config) {
	let last;
	for (let attempt = 0; attempt < 60; attempt++) {
		try {
			const result = new Mongo(address).getDB("admin").runCommand({replSetInitiate:config});
			if (result.ok || result.codeName === "AlreadyInitialized") { return; }
			last = JSON.stringify(result);
		} catch (error) { last = error.message; }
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
	return `function waitForPrimary(address) {
	const admin = new Mongo(address).getDB("admin");
	for (let attempt = 0; attempt < 60; attempt++) {
		try { if (admin.runCommand({hello:1}).isWritablePrimary) { return; } } catch (_) {}
		sleep(1000);
	}
	throw new Error("replica set has no primary at " + address);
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
waitForPrimary("127.0.0.1:27018");
waitForPrimary("127.0.0.1:27028");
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
