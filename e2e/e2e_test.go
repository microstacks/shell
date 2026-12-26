// Copyright 2026 Infranet Technologies, PBC
// Author: Ashish Thakwani
// SPDX-License-Identifier: BUSL-1.1
// Change Date: Four years after first public distribution of this version under BUSL-1.1.
// Change License: MPL-2.0 (see LICENSE).

package e2e

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestSingleNodeCapabilities(t *testing.T) {
	if os.Getenv("MICROSTACKS_E2E") != "1" {
		t.Skip("set MICROSTACKS_E2E=1 to run Docker end-to-end tests")
	}

	binary := build(t)
	image := bootstrap(t)
	cluster := provision(t, image)
	prefetch(t, cluster, "caddy:2", "alpine:3.22", "nginx:alpine", "redis:alpine", "mysql:8.4", "wordpress:latest")
	environment := append(os.Environ(),
		"MICROSTACKS_HOST="+cluster.manager,
		"MICROSTACKS_OVERLAY_IMAGE="+image,
		"MICROSTACKS_GITHUB_TOKEN="+os.Getenv("MICROSTACKS_E2E_GITHUB_TOKEN"),
	)

	t.Run("FilesystemComposition", func(t *testing.T) {
		filesystem(t, binary, environment)
	})
	t.Run("BasicContracts", func(t *testing.T) {
		basic(t, binary, environment, cluster)
	})
	t.Run("CompositionContracts", func(t *testing.T) {
		composition(t, binary, environment)
	})
	t.Run("DependencyCycles", func(t *testing.T) {
		cycles(t, binary, environment)
	})
	t.Run("ServiceRoot", func(t *testing.T) {
		serviceRoot(t, binary, environment)
	})
	t.Run("LateDependency", func(t *testing.T) {
		late(t, binary, environment, cluster)
	})
	t.Run("DeploymentContracts", func(t *testing.T) {
		deployment(t, binary, environment, cluster)
	})
	t.Run("LinksAndRemoval", func(t *testing.T) {
		links(t, binary, environment)
	})
	t.Run("VectorLifecycle", func(t *testing.T) {
		vectorLifecycle(t, binary, environment)
	})
	t.Run("DiffTopology", func(t *testing.T) {
		drift(t, binary, environment)
	})
	t.Run("InventoryAndTeardown", func(t *testing.T) {
		inventory(t, binary, environment, cluster)
	})
	t.Run("AddressVirtualizationAndRoutes", func(t *testing.T) {
		routes(t, binary, environment, cluster)
	})
	t.Run("Ingress", func(t *testing.T) {
		ingress(t, binary, environment, cluster)
	})
	t.Run("KernelBindings", func(t *testing.T) {
		bindings(t, binary, environment, cluster)
	})
	t.Run("DockerStartup", func(t *testing.T) {
		startup(t, binary, environment, cluster)
	})
	t.Run("WordPressMySQL", func(t *testing.T) {
		wordpress(t, binary, environment, cluster)
	})
}

func filesystem(t *testing.T, binary string, environment []string) {
	t.Helper()
	workspace := t.TempDir()
	run := runner{binary: binary, directory: workspace, environment: environment}

	run.expect(t, time.Minute, "map", "caddy:2", "tree")
	run.reject(t, time.Minute, "mount", "alpine:3.22", "tree/child", "--", "sleep", "infinity")
	run.expect(t, time.Minute, "mount", "alpine:3.22", "tree/", "--", "sleep", "infinity")
	run.expect(t, time.Minute, "mount", "nginx:alpine", "tree/api")
	run.expect(t, time.Minute, "mount", "nginx:alpine", "tree/api/v1")
	run.expect(t, time.Minute, "import", "redis:alpine", "tree/redis")

	listing := run.expect(t, 30*time.Second, "ls", "-r", "tree")
	for _, expected := range []string{"tree", "tree/", "tree/api", "tree/api/v1", "tree/redis", "ROUTER", "COMPONENT", "SERVICE"} {
		if !strings.Contains(listing, expected) {
			t.Fatalf("stack ls output does not contain %q:\n%s", expected, listing)
		}
	}
	inspection := run.expect(t, 30*time.Second, "inspect", "tree/redis")
	if !strings.Contains(inspection, `"type": "service"`) {
		t.Fatalf("service inspection is incorrect:\n%s", inspection)
	}
	run.expect(t, 30*time.Second, "update", "--env-add", "ALPHA=1", "tree/")
	inspection = run.expect(t, 30*time.Second, "inspect", "tree/")
	if !strings.Contains(inspection, `"Key": "ALPHA"`) || !strings.Contains(inspection, `"Value": "1"`) {
		t.Fatalf("updated environment is missing:\n%s", inspection)
	}

	run.expect(t, time.Minute, "map", "redis:alpine", "services")
	run.expect(t, time.Minute, "import", "redis:alpine", "services/")
	run.expect(t, time.Minute, "import", "alpine:3.22", "services/worker", "--", "sleep", "infinity")
	run.reject(t, time.Minute, "mount", "nginx:alpine", "services/admin")
	contains(t, run.expect(t, time.Minute, "inspect", "services/"), `"type": "service"`)

	run.expect(t, time.Minute, "map", "caddy:2", "conflict")
	run.expect(t, time.Minute, "mount", "alpine:3.22", "conflict/", "--", "sleep", "infinity")
	run.expect(t, time.Minute, "mount", "nginx:alpine", "conflict/web")
	run.reject(t, time.Minute, "import", "nginx:alpine", "conflict/service")

	for _, stack := range []string{"tree", "services", "conflict"} {
		run.expect(t, time.Minute, "rm", "-r", stack)
	}
}

func routes(t *testing.T, binary string, environment []string, cluster testbed) {
	t.Helper()
	workspace := t.TempDir()
	domain := fmt.Sprintf("routes-%d.microstacks.local", time.Now().UnixNano())
	run := runner{binary: binary, directory: workspace, environment: environment}
	t.Cleanup(func() { _, _ = run.execute(2*time.Minute, "kill", "-r", domain) })

	steps := checks{t: t, run: run}
	steps.command("Map routes domain", "map", "caddy:2", "routes", "--", "caddy", "reverse-proxy", "--from", ":80", "--to", "127.0.0.1:80")
	for index, fixture := range []struct {
		check, name, path string
		absolute, scaled  bool
	}{
		{"Mount routes root", "root", "/", false, false},
		{"Mount scalable route", "api", "/api", false, true},
		{"Mount absolute root child", "raw", "/raw", true, false},
		{"Mount routes a", "a", "/a", false, false},
		{"Mount routes b", "b", "/b", false, false},
		{"Mount routes a x", "x", "/a/x", false, true},
		{"Mount absolute routes a y", "y", "/a/y", true, false},
		{"Mount routes a x i", "i", "/a/x/i", false, false},
	} {
		port := 4100 + index
		arguments := []string{"mount"}
		if fixture.absolute {
			arguments = append(arguments, "--absolute")
		}
		arguments = append(arguments, "--env", "NAME="+fixture.name, "--endpoint", fmt.Sprintf("%d/tcp", port), "--command", "sh", "--arguments", "-c", "--arguments", server(port, fixture.scaled), "alpine:3.22", "routes"+fixture.path)
		steps.command(fixture.check, arguments...)
	}
	steps.command("Stage route Vector Map", "deploy", "--stage", "routes", domain)
	steps.command("Snap routes domain", "snap", "-r", domain)
	steps.running("Wait for route vectors", domain, 9)

	root := container(t, cluster.manager, domain, "/", "component", 1)
	a := container(t, cluster.manager, domain, "/a", "component", 1)
	x := container(t, cluster.manager, domain, "/a/x", "component", 1)
	for _, check := range []struct{ name, source, path, want string }{
		{"Root reaches a", root, "/a/check", "a /check"},
		{"Root reaches a route root slash", root, "/a/", "a /"},
		{"Root reaches a route subpath", root, "/a/ui", "a /ui"},
		{"Root reaches a route subpath slash", root, "/a/ui/", "a /ui/"},
		{"Root reaches b", root, "/b/check", "b /check"},
		{"Root falls back to root for unknown route", root, "/missing", "root /missing"},
		{"A reaches x", a, "/x/check", "x-1 /check"},
		{"A reaches y", a, "/y/check", "y /y/check"},
		{"A falls back to a for unknown route", a, "/missing", "a /missing"},
		{"X reaches i", x, "/i/check", "i /check"},
		{"X falls back to x for unknown route", x, "/missing", "x-1 /missing"},
		{"Root reaches scalable component", root, "/api/check", "api-1 /check"},
		{"Root preserves absolute route", root, "/raw/check", "raw /raw/check"},
	} {
		steps.step(check.name, func(t *testing.T) { request(t, cluster.manager, check.source, check.path, check.want) })
	}
	address := advertised(t, cluster.managerName, domain)
	for _, check := range []struct{ name, path, want string }{
		{"Wait for external route host", "/", "root /"},
		{"External root route", "/", "root /"},
		{"External a route", "/a/check", "a /check"},
		{"External a route root slash", "/a/", "a /"},
		{"External a route subpath", "/a/ui", "a /ui"},
		{"External a route subpath slash", "/a/ui/", "a /ui/"},
		{"External b route", "/b/check", "b /check"},
		{"External a x route", "/a/x/check", "x-1 /check"},
		{"External absolute a y route", "/a/y/check", "y /y/check"},
		{"External a x i route", "/a/x/i/check", "i /check"},
		{"External a handles unknown child", "/a/missing", "a /missing"},
		{"External a x handles unknown child", "/a/x/missing", "x-1 /missing"},
	} {
		steps.step(check.name, func(t *testing.T) { edgeRequest(t, cluster.managerName, domain, address, check.path, check.want) })
	}

	steps.command("Scale route component", "scale", domain+"/api")
	steps.command("Snap scaled route component", "snap", domain+"/api/2")
	steps.running("Wait for scaled route components", domain+"/api", 2)
	steps.step("Stable route reaches component vector one", func(t *testing.T) { edgeRequest(t, cluster.managerName, domain, address, "/api/check", "api-1 /check") })
	steps.step("Stable route reaches component vector two", func(t *testing.T) { edgeRequest(t, cluster.managerName, domain, address, "/api/check", "api-2 /check") })
	steps.step("Root reaches component vector one", func(t *testing.T) { request(t, cluster.manager, root, "/api/check", "api-1 /check") })
	steps.step("Root reaches component vector two", func(t *testing.T) { request(t, cluster.manager, root, "/api/check", "api-2 /check") })
	steps.step("Direct instance listener stays on component vector two", func(t *testing.T) {
		for range 3 {
			out := dock(t, 15*time.Second, "-H", cluster.manager, "exec", root, "wget", "-qO-", "-T", "5", "http://127.0.0.2/api/check")
			if strings.TrimSpace(out) != "api-2 /check" {
				t.Fatalf("direct instance listener served %q, want api-2 /check", out)
			}
		}
	})
	seen := ""
	for attempt := 0; attempt < 60; attempt++ {
		output, _ := command(15*time.Second, "docker", "-H", cluster.manager, "exec", root, "sh", "-c", probe("/api/check"))
		seen += output
		if strings.Contains(seen, "api-1") && strings.Contains(seen, "api-2") {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	if !strings.Contains(seen, "api-1") || !strings.Contains(seen, "api-2") {
		t.Fatalf("component selection did not reach both vectors: %q", seen)
	}

	run.expect(t, 2*time.Minute, "scale", domain+"/a/x")
	run.expect(t, 2*time.Minute, "scale", domain+"/a/x")
	run.expect(t, 5*time.Minute, "snap", domain+"/a/x/2")
	run.expect(t, 5*time.Minute, "snap", domain+"/a/x/3")
	waitRunning(t, run, domain+"/a/x", 3)
	seen = ""
	for attempt := 0; attempt < 90; attempt++ {
		output, _ := command(15*time.Second, "docker", "-H", cluster.manager, "exec", root, "sh", "-c", probe("/a/x/check"))
		seen += output
		if strings.Contains(seen, "x-1") && strings.Contains(seen, "x-2") && strings.Contains(seen, "x-3") {
			break
		}
	}
	for _, expected := range []string{"x-1", "x-2", "x-3"} {
		if !strings.Contains(seen, expected) {
			t.Fatalf("nested component selection did not reach %s: %q", expected, seen)
		}
	}
	steps.command("List routes domain", "ls", "-r", "routes")
	steps.includes("Routes list has root", "routes/\n")
	steps.includes("Routes list has a", "routes/a\n")
	steps.includes("Routes list has b", "routes/b\n")
	steps.includes("Routes list has a x", "routes/a/x\n")
	steps.includes("Routes list has a y", "routes/a/y\n")
	steps.includes("Routes list has a x i", "routes/a/x/i\n")

	run.expect(t, 2*time.Minute, "kill", "-r", domain)
	run.expect(t, time.Minute, "rm", "-r", "routes")
}

func wordpress(t *testing.T, binary string, environment []string, cluster testbed) {
	t.Helper()
	workspace := t.TempDir()
	domain := fmt.Sprintf("wordpress-%d.microstacks.local", time.Now().UnixNano())
	run := runner{binary: binary, directory: workspace, environment: environment}
	t.Cleanup(func() { _, _ = run.execute(2*time.Minute, "kill", "-r", domain) })
	steps := checks{t: t, run: run}

	steps.command("Map WordPress example router", "map", "caddy:2", "wordpress", "--", "caddy", "reverse-proxy", "--from", ":80", "--to", "127.0.0.1:80")
	steps.command("Mount WordPress example root", "mount", "--http-port", "80", "--env", "WORDPRESS_DB_HOST=127.0.0.1", "--env", "WORDPRESS_DB_NAME=wordpress", "--env", "WORDPRESS_DB_USER=root", "--env", "WORDPRESS_DB_PASSWORD=alpha", "wordpress:latest", "wordpress/")
	steps.command("Import WordPress example MySQL", "import", "--volume", "alpha-wordpress-data:/var/lib/mysql", "--env", "MYSQL_DATABASE=wordpress", "--env", "MYSQL_ROOT_PASSWORD=alpha", "mysql:8.4", "wordpress/mysql")
	steps.step("Deploy WordPress example Vector Map", func(t *testing.T) {
		run.expect(t, 8*time.Minute, "deploy", "wordpress", domain)
	})
	steps.step("Wait for WordPress example vectors", func(t *testing.T) {
		waitRunning(t, run, domain, 3)
	})

	root := container(t, cluster.manager, domain, "/", "component", 1)
	steps.step("WordPress example reaches MySQL on loopback", func(t *testing.T) {
		wait(t, 3*time.Minute, func() (string, error) {
			return command(20*time.Second, "docker", "-H", cluster.manager, "exec", root, "php", "-r", `$m=new mysqli("127.0.0.1","root","alpha");if($m->connect_errno){fwrite(STDERR,$m->connect_error);exit(1);}echo "connected\\n";`)
		})
	})
	slug := "microstacks-alpha"
	content := "persisted-through-mysql"
	steps.step("WordPress example creates post through database", func(t *testing.T) {
		dock(t, 2*time.Minute, "-H", cluster.manager, "exec", root, "php", "-r", post(domain, slug, content))
	})
	address := advertised(t, cluster.managerName, domain)
	steps.step("WordPress example serves created post through router", func(t *testing.T) {
		edgeRequest(t, cluster.managerName, domain, address, "/?name="+slug, content)
	})

	t.Run("PersistsAfterMySQLReplacement", func(t *testing.T) {
		mysql := container(t, cluster.manager, domain, "/mysql", "service", 1)
		replace(t, cluster.manager, mysql)
		edgeRequest(t, cluster.managerName, domain, address, "/?name="+slug, content)
	})

	run.expect(t, 2*time.Minute, "kill", "-r", domain)
	run.expect(t, time.Minute, "rm", "-r", "wordpress")
}

func TestMultiNodePlacement(t *testing.T) {
	if os.Getenv("MICROSTACKS_E2E_MULTI") != "1" {
		t.Skip("set MICROSTACKS_E2E_MULTI=1 to run Docker Swarm multi-node tests")
	}

	binary := build(t)
	image := bootstrap(t)
	cluster := provision(t, image, "worker", "peer")
	prefetch(t, cluster, "caddy:2", "alpine:3.22", "redis:alpine")
	environment := append(os.Environ(),
		"MICROSTACKS_HOST="+cluster.manager,
		"MICROSTACKS_OVERLAY_IMAGE="+image,
	)
	t.Run("ManagerAndWorker", func(t *testing.T) {
		placement(t, binary, environment, cluster)
	})
	t.Run("WorkerToWorker", func(t *testing.T) {
		peers(t, binary, environment, cluster)
	})
	t.Run("WorkerDiscoveryWithoutRouter", func(t *testing.T) {
		discoveryWithoutRouter(t, binary, environment, cluster, false)
	})
	t.Run("MapsOnEachWorker", func(t *testing.T) {
		workers(t, binary, environment, cluster)
	})
	t.Run("WorkerHostnameDiscoveryWithoutRouter", func(t *testing.T) {
		support := dock(t, time.Minute, "image", "inspect", "--format",
			`{{index .Config.Labels "com.microstacks.overlay.manager-dns-name"}}`, image)
		if strings.TrimSpace(support) != "true" {
			t.Skip("Overlay image does not support manager DNS hostnames")
		}
		discoveryWithoutRouter(t, binary, environment, cluster, true)
	})
}

func placement(t *testing.T, binary string, environment []string, cluster testbed) {
	t.Helper()
	worker := cluster.workers[0].name
	workspace := t.TempDir()
	domain := fmt.Sprintf("multi-%d.microstacks.local", time.Now().UnixNano())
	run := runner{binary: binary, directory: workspace, environment: environment}
	second := fmt.Sprintf("multi-second-%d.microstacks.local", time.Now().UnixNano())
	failure := fmt.Sprintf("multi-failure-%d.microstacks.local", time.Now().UnixNano())
	t.Cleanup(func() {
		_, _ = run.execute(2*time.Minute, "kill", "-r", domain)
		_, _ = run.execute(2*time.Minute, "kill", "-r", second)
		_, _ = run.execute(2*time.Minute, "kill", "-r", failure)
	})

	run.expect(t, time.Minute, "map", "caddy:2", "multi", "--", "caddy", "reverse-proxy", "--from", ":80", "--to", "127.0.0.1:80")
	run.expect(t, time.Minute, "mount", "alpine:3.22", "multi/", "--", "sleep", "infinity")
	run.expect(t, time.Minute, "import", "redis:alpine", "multi/redis")
	run.expect(t, 3*time.Minute, "deploy", "--stage", "multi", domain)
	run.expect(t, 3*time.Minute, "snap", domain, cluster.managerName)
	run.expect(t, 3*time.Minute, "snap", domain+"/1", cluster.managerName)
	run.expect(t, 5*time.Minute, "snap", domain+"/redis/1", worker)

	listing := wait(t, 3*time.Minute, func() (string, error) {
		output, err := run.execute(30*time.Second, "ps", "-r", domain)
		if err != nil || strings.Count(output, "running") < 3 {
			return output, fmt.Errorf("vectors are not running: %w", err)
		}
		return output, nil
	})
	if !line(listing, domain+"/redis/1", worker) {
		t.Fatalf("Redis vector is not on %s:\n%s", worker, listing)
	}
	if !line(listing, domain+"/1", cluster.managerName) {
		t.Fatalf("component vector is not on %s:\n%s", cluster.managerName, listing)
	}

	service := strings.TrimSpace(dock(t, time.Minute,
		"-H", cluster.manager, "service", "ls", "-q",
		"--filter", "label=com.microstacks.vector.map="+domain,
		"--filter", "label=com.microstacks.block.type=component",
	))
	if service == "" {
		t.Fatalf("component service for %s was not found", domain)
	}
	task := strings.TrimSpace(dock(t, time.Minute, "-H", cluster.manager, "service", "ps", "-q", "--filter", "desired-state=running", service))
	container := strings.TrimSpace(dock(t, time.Minute, "-H", cluster.manager, "inspect", "-f", "{{.Status.ContainerStatus.ContainerID}}", task))
	if container == "" {
		t.Fatalf("component container for %s was not found", domain)
	}
	wait(t, time.Minute, func() (string, error) {
		return command(15*time.Second, "docker", "-H", cluster.manager, "exec", container, "nc", "-z", "-w", "5", "127.0.0.1", "6379")
	})

	run.expect(t, 2*time.Minute, "scale", domain+"/redis")
	run.expect(t, 5*time.Minute, "snap", domain+"/redis/2", cluster.managerName)
	listing = wait(t, 3*time.Minute, func() (string, error) {
		output, err := run.execute(30*time.Second, "ps", "-r", domain+"/redis")
		if err != nil || !line(output, domain+"/redis/2", cluster.managerName) {
			return output, fmt.Errorf("scaled vector is not on manager: %w", err)
		}
		return output, nil
	})
	if !line(listing, domain+"/redis/1", worker) {
		t.Fatalf("first Redis vector moved unexpectedly:\n%s", listing)
	}
	wait(t, time.Minute, func() (string, error) {
		return command(15*time.Second, "docker", "-H", cluster.manager, "exec", container, "nc", "-z", "-w", "5", "127.0.0.2", "6379")
	})

	run.expect(t, 3*time.Minute, "deploy", "--stage", "multi", second)
	run.expect(t, 3*time.Minute, "snap", second, worker)
	run.expect(t, 3*time.Minute, "snap", second+"/1", worker)
	run.expect(t, 3*time.Minute, "snap", second+"/redis/1", cluster.managerName)
	secondListing := waitRunning(t, run, second, 3)
	if !line(secondListing, second+"/1", worker) || !line(secondListing, second+"/redis/1", cluster.managerName) {
		t.Fatalf("second Vector Map placement is incorrect:\n%s", secondListing)
	}
	if strings.Contains(secondListing, second+"/redis/2") {
		t.Fatalf("scaling the first Vector Map changed the second map:\n%s", secondListing)
	}

	run.expect(t, 3*time.Minute, "deploy", "--stage", "multi", failure)
	failed := run.reject(t, time.Minute, "snap", failure, "missing-worker")
	if !strings.Contains(strings.ToLower(failed), "node") {
		t.Fatalf("missing worker failure is not actionable:\n%s", failed)
	}
	run.expect(t, 2*time.Minute, "kill", "-r", failure)
}

func peers(t *testing.T, binary string, environment []string, cluster testbed) {
	t.Helper()
	current := example(t, binary, environment, "peers")
	defer current.cleanup()
	run, domain := current.run, current.domain
	worker, peer := cluster.workers[0], cluster.workers[1]
	id := strings.TrimSpace(dock(t, time.Minute, "-H", cluster.manager, "node", "inspect", "-f", "{{.ID}}", worker.name))
	address := strings.TrimSpace(dock(t, time.Minute, "-H", cluster.manager, "node", "inspect", "-f", "{{.Status.Addr}}", peer.name))

	run.expect(t, time.Minute, "map", "caddy:2", current.control, "--", "caddy", "reverse-proxy", "--from", ":80", "--to", "127.0.0.1:80")
	run.expect(t, time.Minute, "mount", "--env", "NAME=peer-root", "--endpoint", "4100/tcp", "--command", "sh", "--arguments", "-c", "--arguments", server(4100, false), "alpine:3.22", current.control+"/")
	run.expect(t, time.Minute, "import", "redis:alpine", current.control+"/redis")
	current.stage()
	run.reject(t, time.Minute, "snap", domain, "tcp://"+address+":2375")
	run.expect(t, 5*time.Minute, "snap", domain+"/1", id)
	run.expect(t, 5*time.Minute, "snap", domain+"/redis/1", peer.name)
	run.expect(t, 5*time.Minute, "snap", domain, address)
	listing := waitRunning(t, run, domain, 3)
	if !line(listing, domain+"/1", worker.name) || !line(listing, domain+"/redis/1", peer.name) {
		t.Fatalf("worker placement differs from the requested split:\n%s", listing)
	}

	root := container(t, cluster.manager, domain, "/", "component", 1)
	router := container(t, cluster.manager, domain, domain, "gateway", 1)
	request(t, peer.endpoint, router, "/check", "peer-root /check")
	wait(t, time.Minute, func() (string, error) {
		output, err := command(10*time.Second, "docker", "-H", worker.endpoint, "exec", root, "sh", "-c", `printf 'PING\r\n' | nc -w 3 127.0.0.1 6379`)
		if err != nil || !strings.Contains(output, "+PONG") {
			return output, fmt.Errorf("worker cannot reach its peer's Redis vector: %v", err)
		}
		return output, nil
	})
}

func discoveryWithoutRouter(t *testing.T, binary string, environment []string, cluster testbed, hostname bool) {
	t.Helper()
	// Make the worker agents' old manager API path unusable. The manager
	// Overlay itself is configured with its own local Docker socket.
	environment = append(append([]string(nil), environment...), "MICROSTACKS_SWARM_ENDPOINT=tcp://127.0.0.1:1")
	original := environment
	if hostname {
		environment = append(environment, "MICROSTACKS_MANAGER_DNS="+cluster.managerName+".test",
			"MICROSTACKS_MANAGER_DNS_BOOTSTRAP=127.0.0.11")
	}
	current := example(t, binary, environment, "manager-dns")
	defer current.cleanup()
	run, domain := current.run, current.domain
	worker, peer := cluster.workers[0], cluster.workers[1]
	run.expect(t, time.Minute, "map", "caddy:2", current.control)
	run.expect(t, time.Minute, "mount", "alpine:3.22", current.control+"/", "--", "sleep", "infinity")
	run.expect(t, time.Minute, "import", "redis:alpine", current.control+"/redis")
	current.stage()
	run.expect(t, 5*time.Minute, "snap", domain+"/1", worker.name)
	next := run
	next.environment = original
	next.expect(t, 5*time.Minute, "snap", domain+"/redis/1", peer.name)

	listing := waitRunning(t, run, domain, 2)
	if !line(listing, domain+"/1", worker.name) || !line(listing, domain+"/redis/1", peer.name) {
		t.Fatalf("expected app and Redis on separate workers:\n%s", listing)
	}
	root := container(t, cluster.manager, domain, "/", "component", 1)
	redis := container(t, cluster.manager, domain, "/redis", "service", 1)
	for _, probe := range []struct {
		node node
		task string
	}{{worker, root}, {peer, redis}} {
		if hostname {
			gateway := strings.TrimSpace(dock(t, time.Minute, "-H", probe.node.endpoint, "network", "inspect", "-f",
				"{{range .IPAM.Config}}{{.Gateway}}{{end}}", "docker_gwbridge"))
			actual := strings.TrimSpace(dock(t, time.Minute, "-H", probe.node.endpoint, "exec", probe.task, "printenv", "DNS"))
			if actual != gateway {
				t.Fatalf("vector DNS on %s = %q, want its local bridge gateway %q", probe.node.name, actual, gateway)
			}
		}
		wait(t, time.Minute, func() (string, error) {
			return command(10*time.Second, "docker", "-H", probe.node.endpoint, "exec", probe.task, "sh", "-c",
				`test ! -e /overlay/discovery-endpoint &&
				 test ! -e /run/microstacks-host &&
				 test -z "${MICROSTACKS_DISCOVERY_ENDPOINT+x}" &&
				 nslookup -type=A example.com.`)
		})
	}
	logs := dock(t, time.Minute, "-H", cluster.manager, "logs", "microstacks-host-overlay")
	mounts := dock(t, time.Minute, "-H", cluster.manager, "inspect", "--format", "{{range .Mounts}}{{println .Source}}{{end}}", "microstacks-host-overlay")
	if strings.Contains(mounts, "/run/microstacks") {
		t.Fatalf("manager Overlay still bind-mounts host runtime state:\n%s", mounts)
	}
	if got := strings.Count(logs, "Manager DNS forwarded example.com."); got < 2 {
		t.Fatalf("expected manager Overlay to forward regular DNS for both workers; forwarded %d queries", got)
	}
	for _, server := range []string{"127.0.0.1", "127.0.6.53"} {
		out := dock(t, time.Minute, "exec", cluster.managerName, "nslookup", "-type=A", "2.localhost.", server)
		if !strings.Contains(out, "127.0.0.2") {
			t.Fatalf("manager DNS did not answer on the edge address %s:\n%s", server, out)
		}
	}
	wait(t, time.Minute, func() (string, error) {
		out, err := command(10*time.Second, "docker", "-H", worker.endpoint, "exec", root, "sh", "-c",
			`test ! -e /run/microstacks-host &&
			 test -z "${MICROSTACKS_DISCOVERY_ENDPOINT+x}" &&
			 printf 'PING\r\n' | nc -w 3 127.0.0.1 6379`)
		if err != nil || !strings.Contains(out, "+PONG") {
			return out, fmt.Errorf("Redis on the other worker did not answer through manager DNS: %v", err)
		}
		return out, nil
	})
	router := strings.TrimSpace(dock(t, time.Minute, "-H", cluster.manager, "service", "ls", "-q",
		"--filter", "label=com.microstacks.vector.map="+domain,
		"--filter", "label=com.microstacks.block.path="+domain))
	if router == "" {
		t.Fatal("staged router was not found")
	}
	if replicas := strings.TrimSpace(dock(t, time.Minute, "-H", cluster.manager,
		"service", "inspect", "-f", "{{.Spec.Mode.Replicated.Replicas}}", router)); replicas != "0" {
		t.Fatalf("router ran during discovery: replicas=%s", replicas)
	}
	run.expect(t, time.Minute, "diff", domain)
	t.Log("Both workers resolved external DNS through the manager, and Redis returned PONG with the router stopped and no discovery file or socket")
}

func build(t *testing.T) string {
	t.Helper()
	if binary := strings.TrimSpace(os.Getenv("MICROSTACKS_E2E_STACK_BIN")); binary != "" {
		return binary
	}
	root, err := filepath.Abs("..")
	if err != nil {
		t.Fatal(err)
	}
	binary := filepath.Join(t.TempDir(), "stack")
	current := exec.Command("go", "build", "-trimpath", "-o", binary, ".")
	current.Dir = root
	current.Env = os.Environ()
	if output, err := current.CombinedOutput(); err != nil {
		t.Fatalf("build stack: %v\n%s", err, output)
	}
	return binary
}

func server(port int, instance bool) string {
	identity := `\$NAME`
	if instance {
		identity += `-\$INSTANCE`
	}
	return fmt.Sprintf(`while true; do nc -lp %d -e sh -c 'read -t 1 method path version || exit; body="%s \$path"; printf "HTTP/1.1 200 OK\r\nContent-Length: %%s\r\nConnection: close\r\n\r\n%%s" "\${#body}" "\$body"'; done`, port, identity)
}

func waitRunning(t *testing.T, run runner, target string, count int) string {
	t.Helper()
	return wait(t, 3*time.Minute, func() (string, error) {
		output, err := run.execute(30*time.Second, "ps", "-r", target)
		if err != nil {
			return output, err
		}
		if running := strings.Count(output, "running"); running < count {
			return output, fmt.Errorf("want %d running vectors, got %d", count, running)
		}
		return output, nil
	})
}

func request(t *testing.T, manager, container, path, expected string) string {
	t.Helper()
	return wait(t, time.Minute, func() (string, error) {
		output, err := command(15*time.Second, "docker", "-H", manager, "exec", container, "sh", "-c", probe(path))
		if err != nil || !strings.Contains(output, expected) {
			return output, fmt.Errorf("response does not contain %q", expected)
		}
		return output, nil
	})
}

func probe(path string) string {
	return requestline(path, "local")
}

func requestline(path, host string) string {
	return fmt.Sprintf("printf 'GET %s HTTP/1.1\\r\\nHost: %s\\r\\nConnection: close\\r\\n\\r\\n' | nc -w 2 127.0.0.1 80", path, host)
}

func post(host, slug, content string) string {
	return fmt.Sprintf(`chdir('/var/www/html');
$_SERVER['HTTP_HOST'] = %[1]q;
$_SERVER['SERVER_NAME'] = %[1]q;
$_SERVER['REQUEST_URI'] = '/';
define('WP_INSTALLING', true);
require_once 'wp-load.php';
require_once ABSPATH . 'wp-admin/includes/upgrade.php';
if (!is_blog_installed()) {
	wp_install('Microstacks Alpha', 'admin', 'admin@example.com', true, '', 'microstacks');
}
update_option('home', 'http://' . %[1]q);
update_option('siteurl', 'http://' . %[1]q);
$post = get_page_by_path(%[2]q, OBJECT, 'post');
$data = array(
	'post_title' => 'Microstacks data path post',
	'post_content' => %[3]q,
	'post_status' => 'publish',
	'post_name' => %[2]q,
	'post_type' => 'post',
);
if ($post) {
	$data['ID'] = $post->ID;
	$id = wp_update_post($data, true);
} else {
	$id = wp_insert_post($data, true);
}
if (is_wp_error($id)) {
	fwrite(STDERR, $id->get_error_message());
	exit(1);
}
echo "post-ready ".$id."\n";`, host, slug, content)
}

func container(t *testing.T, manager, mapping, path, kind string, index int) string {
	t.Helper()
	service := strings.TrimSpace(dock(t, time.Minute,
		"-H", manager, "service", "ls", "-q",
		"--filter", "label=com.microstacks.vector.map="+mapping,
		"--filter", "label=com.microstacks.block.path="+path,
		"--filter", "label=com.microstacks.block.type="+kind,
		"--filter", "label=com.microstacks.vector.index="+strconv.Itoa(index),
	))
	if service == "" || strings.Contains(service, "\n") {
		t.Fatalf("one service for %s%s/%d was not found: %q", mapping, path, index, service)
	}
	task := strings.TrimSpace(dock(t, time.Minute, "-H", manager, "service", "ps", "-q", "--filter", "desired-state=running", service))
	if task == "" {
		t.Fatalf("running task for service %s was not found", service)
	}
	container := strings.TrimSpace(dock(t, time.Minute, "-H", manager, "inspect", "-f", "{{.Status.ContainerStatus.ContainerID}}", task))
	if container == "" {
		t.Fatalf("container for service %s was not found", service)
	}
	return container
}

func replace(t *testing.T, manager, current string) {
	t.Helper()
	service := owner(t, manager, current)
	dock(t, time.Minute, "-H", manager, "service", "update", "--detach=true", "--force", service)
	replacement(t, manager, service, current)
}

func owner(t *testing.T, manager, container string) string {
	t.Helper()
	return strings.TrimSpace(dock(t, time.Minute, "-H", manager, "inspect", "-f", `{{index .Config.Labels "com.docker.swarm.service.id"}}`, container))
}

func replacement(t *testing.T, manager, service, current string) {
	t.Helper()
	wait(t, 3*time.Minute, func() (string, error) {
		output, err := command(15*time.Second, "docker", "-H", manager, "ps", "--no-trunc", "-q", "--filter", "label=com.docker.swarm.service.id="+service)
		replacement := strings.TrimSpace(output)
		if err != nil || replacement == "" || strings.Contains(replacement, current) {
			return output, fmt.Errorf("waiting for replacement task: %v", err)
		}
		return output, nil
	})
}

func bootstrap(t *testing.T) string {
	t.Helper()
	image := strings.TrimSpace(os.Getenv("MICROSTACKS_E2E_OVERLAY_IMAGE"))
	if image == "" {
		image = "microstacks/overlay:alpha"
	}
	if output, err := command(time.Minute, "docker", "image", "inspect", image); err != nil {
		t.Fatalf("load the runtime image %s before running this suite: %v\n%s", image, err, output)
	}
	return image
}

type testbed struct {
	manager     string
	managerName string
	workers     []node
}

type node struct {
	name     string
	endpoint string
}

func prefetch(t *testing.T, cluster testbed, images ...string) {
	t.Helper()
	if os.Getenv("MICROSTACKS_E2E_PREFETCH") != "1" {
		return
	}
	timeout := 5 * time.Minute
	if value := os.Getenv("MICROSTACKS_E2E_PREFETCH_TIMEOUT"); value != "" {
		var err error
		timeout, err = time.ParseDuration(value)
		if err != nil || timeout <= 0 {
			t.Fatalf("invalid MICROSTACKS_E2E_PREFETCH_TIMEOUT %q: expected a positive Go duration", value)
		}
	}
	nodes := append([]node{{name: cluster.managerName, endpoint: cluster.manager}}, cluster.workers...)
	for _, current := range nodes {
		for _, image := range images {
			t.Logf("Pulling fixture %s on %s", image, current.name)
			dock(t, timeout, "-H", current.endpoint, "pull", image)
		}
	}
}

func provision(t *testing.T, image string, roles ...string) testbed {
	t.Helper()
	suffix := strconv.FormatInt(time.Now().UnixNano(), 36)
	network := "microstacks-alpha-" + suffix
	managerName := "microstacks-manager-" + suffix
	names := []string{managerName}
	for _, role := range roles {
		names = append(names, "microstacks-"+role+"-"+suffix)
	}
	dind := strings.TrimSpace(os.Getenv("MICROSTACKS_E2E_DIND_IMAGE"))
	if dind == "" {
		dind = "docker:29-dind"
	}
	dock(t, 2*time.Minute, "network", "create", network)
	t.Cleanup(func() {
		_, _ = command(time.Minute, "docker", append([]string{"rm", "-f", "-v"}, names...)...)
		_, _ = command(time.Minute, "docker", "network", "rm", network)
	})
	var nodes []node
	for _, name := range names {
		dock(t, 5*time.Minute,
			"run", "-d", "--privileged", "--name", name, "--hostname", name,
			"--network", network, "--network-alias", name+".test", "-e", "DOCKER_TLS_CERTDIR=", "-p", "127.0.0.1::2375",
			dind, "--host=tcp://0.0.0.0:2375", "--host=unix:///var/run/docker.sock",
		)
		nodes = append(nodes, node{name: name, endpoint: endpoint(t, name)})
	}
	manager := nodes[0].endpoint
	for _, current := range nodes {
		wait(t, 2*time.Minute, func() (string, error) {
			return command(10*time.Second, "docker", "-H", current.endpoint, "info")
		})
	}

	tarball := filepath.Join(t.TempDir(), "overlay.tar")
	dock(t, 2*time.Minute, "image", "save", "-o", tarball, image)
	for _, current := range nodes {
		dock(t, 2*time.Minute, "-H", current.endpoint, "image", "load", "-i", tarball)
	}

	managerIP := strings.TrimSpace(dock(t, time.Minute, "inspect", "-f", "{{range .NetworkSettings.Networks}}{{.IPAddress}}{{end}}", managerName))
	dock(t, time.Minute, "-H", manager, "swarm", "init", "--advertise-addr", managerIP)
	workers := nodes[1:]
	if len(workers) > 0 {
		token := strings.TrimSpace(dock(t, time.Minute, "-H", manager, "swarm", "join-token", "-q", "worker"))
		for _, worker := range workers {
			dock(t, time.Minute, "-H", worker.endpoint, "swarm", "join", "--token", token, managerIP+":2377")
			wait(t, time.Minute, func() (string, error) {
				output, err := command(10*time.Second, "docker", "-H", manager, "node", "inspect", worker.name, "--format", "{{.Status.State}}")
				if err != nil || strings.TrimSpace(output) != "ready" {
					return output, fmt.Errorf("worker %s is not ready: %v", worker.name, err)
				}
				return output, nil
			})
			dock(t, time.Minute, "-H", manager, "node", "update", "--label-add", "com.microstacks.runtime.docker.endpoint="+worker.endpoint, worker.name)
		}
	}
	return testbed{manager: manager, managerName: managerName, workers: workers}
}

func endpoint(t *testing.T, container string) string {
	t.Helper()
	output := strings.TrimSpace(dock(t, time.Minute, "port", container, "2375/tcp"))
	_, port, found := strings.Cut(output, ":")
	if !found || strings.TrimSpace(port) == "" {
		t.Fatalf("Docker API port for %s is invalid: %q", container, output)
	}
	return "tcp://127.0.0.1:" + strings.TrimSpace(port)
}

func dock(t *testing.T, timeout time.Duration, arguments ...string) string {
	t.Helper()
	output, err := command(timeout, "docker", arguments...)
	if err != nil {
		t.Fatalf("docker %s: %v\n%s", strings.Join(arguments, " "), err, output)
	}
	return output
}

func command(timeout time.Duration, name string, arguments ...string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	current := exec.CommandContext(ctx, name, arguments...)
	output, err := current.CombinedOutput()
	if ctx.Err() != nil {
		return string(output), ctx.Err()
	}
	return string(output), err
}

func line(output, address, node string) bool {
	for _, current := range strings.Split(output, "\n") {
		if strings.Contains(current, address) && strings.Contains(current, node) {
			return true
		}
	}
	return false
}

type runner struct {
	binary      string
	directory   string
	environment []string
}

func (current runner) execute(timeout time.Duration, arguments ...string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	command := exec.CommandContext(ctx, current.binary, arguments...)
	command.Dir = current.directory
	command.Env = current.environment
	output, err := command.CombinedOutput()
	if ctx.Err() != nil {
		return string(output), ctx.Err()
	}
	return string(output), err
}

func (current runner) expect(t *testing.T, timeout time.Duration, arguments ...string) string {
	t.Helper()
	output, err := current.execute(timeout, arguments...)
	if err != nil {
		t.Fatalf("stack %s: %v\n%s", strings.Join(arguments, " "), err, output)
	}
	return output
}

func (current runner) reject(t *testing.T, timeout time.Duration, arguments ...string) string {
	t.Helper()
	output, err := current.execute(timeout, arguments...)
	if err == nil {
		t.Fatalf("stack %s unexpectedly succeeded:\n%s", strings.Join(arguments, " "), output)
	}
	var exit *exec.ExitError
	if !errors.As(err, &exit) {
		t.Fatalf("stack %s could not report a rejection: %v\n%s", strings.Join(arguments, " "), err, output)
	}
	return output
}

func wait(t *testing.T, timeout time.Duration, ready func() (string, error)) string {
	t.Helper()
	deadline := time.Now().Add(timeout)
	var output string
	var err error
	for time.Now().Before(deadline) {
		output, err = ready()
		if err == nil {
			return output
		}
		time.Sleep(time.Second)
	}
	t.Fatalf("timed out waiting for vectors: %v\n%s", err, output)
	return output
}
