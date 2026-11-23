// Copyright 2026 Infranet, PBC
// Author: Ashish Thakwani
// SPDX-License-Identifier: BUSL-1.1
// Change Date: Four years after first public distribution of this version under BUSL-1.1.
// Change License: MPL-2.0 (see LICENSE).

package e2e

import (
	"context"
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
	environment := append(os.Environ(),
		"MICROSTACKS_HOST="+cluster.manager,
		"MICROSTACKS_INIT_IMAGE="+image,
	)

	t.Run("FilesystemComposition", func(t *testing.T) {
		filesystem(t, binary, environment)
	})
	t.Run("VectorLifecycle", func(t *testing.T) {
		lifecycle(t, binary, environment)
	})
	t.Run("AddressVirtualizationAndRoutes", func(t *testing.T) {
		routes(t, binary, environment, cluster)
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

	run.expect(t, time.Minute, "map", "caddy:2", "conflict")
	run.expect(t, time.Minute, "mount", "alpine:3.22", "conflict/", "--", "sleep", "infinity")
	run.expect(t, time.Minute, "mount", "nginx:alpine", "conflict/web")
	run.reject(t, time.Minute, "import", "nginx:alpine", "conflict/service")

	for _, stack := range []string{"tree", "services", "conflict"} {
		run.expect(t, time.Minute, "rm", "-r", stack)
	}
}

func lifecycle(t *testing.T, binary string, environment []string) {
	t.Helper()
	workspace := t.TempDir()
	domain := fmt.Sprintf("life-%d.microstacks.local", time.Now().UnixNano())
	run := runner{binary: binary, directory: workspace, environment: environment}
	t.Cleanup(func() { _, _ = run.execute(2*time.Minute, "kill", "-r", domain) })

	run.expect(t, time.Minute, "map", "caddy:2", "life", "--", "caddy", "reverse-proxy", "--from", ":80", "--to", "127.0.0.1:80")
	run.expect(t, time.Minute, "mount", "--http-port", "80", "nginx:alpine", "life/")
	run.expect(t, time.Minute, "import", "redis:alpine", "life/redis")

	run.expect(t, 5*time.Minute, "deploy", "life", domain)
	wait(t, 3*time.Minute, func() (string, error) {
		output, err := run.execute(30*time.Second, "ps", "-r", domain)
		if err != nil || strings.Count(output, "running") < 3 {
			return output, fmt.Errorf("vectors are not running: %w", err)
		}
		return output, nil
	})
	clean := run.expect(t, time.Minute, "diff", domain)
	if !strings.Contains(clean, "No differences") {
		t.Fatalf("clean vector map differs from its Block Stack:\n%s", clean)
	}

	run.expect(t, time.Minute, "update", "--env-add", "ALPHA=2", "life/")
	changed := run.reject(t, time.Minute, "diff", domain)
	if !strings.Contains(changed, "changed") {
		t.Fatalf("diff did not report the changed root vector:\n%s", changed)
	}
	run.expect(t, 3*time.Minute, "upgrade", domain+"/")
	clean = run.expect(t, time.Minute, "diff", domain)
	if !strings.Contains(clean, "No differences") {
		t.Fatalf("upgraded vector map still differs:\n%s", clean)
	}

	run.expect(t, 2*time.Minute, "scale", domain+"/redis")
	run.expect(t, 5*time.Minute, "snap", "-r", domain+"/redis")
	wait(t, 3*time.Minute, func() (string, error) {
		output, err := run.execute(30*time.Second, "ps", "-r", domain+"/redis")
		if err != nil || !strings.Contains(output, domain+"/redis/2") {
			return output, fmt.Errorf("scaled vector is not visible: %w", err)
		}
		return output, nil
	})
	run.expect(t, time.Minute, "logs", "--tail", "5", domain+"/redis/1")

	run.expect(t, 2*time.Minute, "kill", "-r", domain)
	run.reject(t, time.Minute, "ps", domain)
	run.expect(t, time.Minute, "rm", "-r", "life")
}

func routes(t *testing.T, binary string, environment []string, cluster testbed) {
	t.Helper()
	workspace := t.TempDir()
	domain := fmt.Sprintf("routes-%d.microstacks.local", time.Now().UnixNano())
	run := runner{binary: binary, directory: workspace, environment: environment}
	t.Cleanup(func() { _, _ = run.execute(2*time.Minute, "kill", "-r", domain) })

	run.expect(t, time.Minute, "map", "caddy:2", "routes", "--", "caddy", "reverse-proxy", "--from", ":80", "--to", "127.0.0.1:80")
	run.expect(t, time.Minute, "mount", "--env", "NAME=root", "--endpoint", "4100/tcp", "--command", "sh", "--arguments", "-c", "--arguments", server(4100, false), "alpine:3.22", "routes/")
	run.expect(t, time.Minute, "mount", "--env", "NAME=api", "--endpoint", "4101/tcp", "--command", "sh", "--arguments", "-c", "--arguments", server(4101, true), "alpine:3.22", "routes/api")
	run.expect(t, time.Minute, "mount", "--absolute", "--env", "NAME=raw", "--endpoint", "4102/tcp", "--command", "sh", "--arguments", "-c", "--arguments", server(4102, false), "alpine:3.22", "routes/raw")
	run.expect(t, 5*time.Minute, "deploy", "routes", domain)
	waitRunning(t, run, domain, 4)

	root := container(t, cluster.manager, domain, "/", "component", 1)
	request(t, cluster.manager, root, "/api/check", "api-1 /check")
	request(t, cluster.manager, root, "/raw/check", "raw /raw/check")

	run.expect(t, 2*time.Minute, "scale", domain+"/api")
	run.expect(t, 5*time.Minute, "snap", domain+"/api/2")
	waitRunning(t, run, domain+"/api", 2)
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

	run.expect(t, 2*time.Minute, "kill", "-r", domain)
	run.expect(t, time.Minute, "rm", "-r", "routes")
}

func wordpress(t *testing.T, binary string, environment []string, cluster testbed) {
	t.Helper()
	workspace := t.TempDir()
	domain := fmt.Sprintf("wordpress-%d.microstacks.local", time.Now().UnixNano())
	run := runner{binary: binary, directory: workspace, environment: environment}
	t.Cleanup(func() { _, _ = run.execute(2*time.Minute, "kill", "-r", domain) })

	run.expect(t, time.Minute, "map", "caddy:2", "wordpress", "--", "caddy", "reverse-proxy", "--from", ":80", "--to", "127.0.0.1:80")
	run.expect(t, 2*time.Minute, "mount", "--http-port", "80", "--env", "WORDPRESS_DB_HOST=127.0.0.1", "--env", "WORDPRESS_DB_USER=root", "--env", "WORDPRESS_DB_PASSWORD=alpha", "wordpress:latest", "wordpress/")
	run.expect(t, 2*time.Minute, "import", "--env", "MYSQL_ROOT_PASSWORD=alpha", "mysql:8.4", "wordpress/mysql")
	run.expect(t, 8*time.Minute, "deploy", "wordpress", domain)
	waitRunning(t, run, domain, 3)

	root := container(t, cluster.manager, domain, "/", "component", 1)
	wait(t, 3*time.Minute, func() (string, error) {
		return command(20*time.Second, "docker", "-H", cluster.manager, "exec", root, "php", "-r", `$m=new mysqli("127.0.0.1","root","alpha");if($m->connect_errno){fwrite(STDERR,$m->connect_error);exit(1);}echo "connected\\n";`)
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
	cluster := provision(t, image)

	workspace := t.TempDir()
	domain := fmt.Sprintf("multi-%d.microstacks.local", time.Now().UnixNano())
	environment := append(os.Environ(),
		"MICROSTACKS_HOST="+cluster.manager,
		"MICROSTACKS_INIT_IMAGE="+image,
	)
	run := runner{binary: binary, directory: workspace, environment: environment}
	t.Cleanup(func() { _, _ = run.execute(2*time.Minute, "kill", "-r", domain) })

	run.expect(t, time.Minute, "map", "caddy:2", "multi", "--", "caddy", "reverse-proxy", "--from", ":80", "--to", "127.0.0.1:80")
	run.expect(t, time.Minute, "mount", "alpine:3.22", "multi/", "--", "sleep", "infinity")
	run.expect(t, time.Minute, "import", "redis:alpine", "multi/redis")
	run.expect(t, 3*time.Minute, "deploy", "--stage", "multi", domain)
	run.expect(t, 3*time.Minute, "snap", domain, cluster.managerName)
	run.expect(t, 3*time.Minute, "snap", domain+"/1", cluster.managerName)
	run.expect(t, 5*time.Minute, "snap", domain+"/redis/1", cluster.workerName)

	listing := wait(t, 3*time.Minute, func() (string, error) {
		output, err := run.execute(30*time.Second, "ps", "-r", domain)
		if err != nil || strings.Count(output, "running") < 3 {
			return output, fmt.Errorf("vectors are not running: %w", err)
		}
		return output, nil
	})
	if !line(listing, domain+"/redis/1", cluster.workerName) {
		t.Fatalf("Redis vector is not on %s:\n%s", cluster.workerName, listing)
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
	if !line(listing, domain+"/redis/1", cluster.workerName) {
		t.Fatalf("first Redis vector moved unexpectedly:\n%s", listing)
	}
	wait(t, time.Minute, func() (string, error) {
		return command(15*time.Second, "docker", "-H", cluster.manager, "exec", container, "nc", "-z", "-w", "5", "127.0.0.2", "6379")
	})
}

func build(t *testing.T) string {
	t.Helper()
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
		if err != nil || strings.Count(output, "running") < count {
			return output, fmt.Errorf("want %d running vectors: %w", count, err)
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
	return fmt.Sprintf("printf 'GET %s HTTP/1.1\\r\\nHost: local\\r\\nConnection: close\\r\\n\\r\\n' | nc -w 2 127.0.0.1 80", path)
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

func bootstrap(t *testing.T) string {
	t.Helper()
	image := strings.TrimSpace(os.Getenv("MICROSTACKS_E2E_INIT_IMAGE"))
	if image == "" {
		image = "microstacks/init:0.1.0-alpha.2"
	}
	if _, err := command(time.Minute, "docker", "image", "inspect", image); err != nil {
		t.Skipf("load the private init image %s before running this test: %v", image, err)
	}
	return image
}

type testbed struct {
	manager     string
	worker      string
	managerName string
	workerName  string
}

func provision(t *testing.T, image string) testbed {
	t.Helper()
	suffix := strconv.FormatInt(time.Now().UnixNano(), 36)
	network := "microstacks-alpha-" + suffix
	managerName := "microstacks-manager-" + suffix
	workerName := "microstacks-worker-" + suffix
	dind := strings.TrimSpace(os.Getenv("MICROSTACKS_E2E_DIND_IMAGE"))
	if dind == "" {
		dind = "docker:29-dind"
	}
	dock(t, 2*time.Minute, "network", "create", network)
	t.Cleanup(func() {
		_, _ = command(time.Minute, "docker", "rm", "-f", managerName, workerName)
		_, _ = command(time.Minute, "docker", "network", "rm", network)
	})
	for _, name := range []string{managerName, workerName} {
		dock(t, 5*time.Minute,
			"run", "-d", "--privileged", "--name", name, "--hostname", name,
			"--network", network, "-e", "DOCKER_TLS_CERTDIR=", "-p", "127.0.0.1::2375",
			dind, "--host=tcp://0.0.0.0:2375", "--host=unix:///var/run/docker.sock",
		)
	}
	manager := endpoint(t, managerName)
	worker := endpoint(t, workerName)
	for _, current := range []string{manager, worker} {
		wait(t, 2*time.Minute, func() (string, error) {
			return command(10*time.Second, "docker", "-H", current, "info")
		})
	}

	tarball := filepath.Join(t.TempDir(), "init.tar")
	dock(t, 2*time.Minute, "image", "save", "-o", tarball, image)
	dock(t, 2*time.Minute, "-H", manager, "image", "load", "-i", tarball)
	dock(t, 2*time.Minute, "-H", worker, "image", "load", "-i", tarball)

	managerIP := strings.TrimSpace(dock(t, time.Minute, "inspect", "-f", "{{range .NetworkSettings.Networks}}{{.IPAddress}}{{end}}", managerName))
	dock(t, time.Minute, "-H", manager, "swarm", "init", "--advertise-addr", managerIP)
	token := strings.TrimSpace(dock(t, time.Minute, "-H", manager, "swarm", "join-token", "-q", "worker"))
	dock(t, time.Minute, "-H", worker, "swarm", "join", "--token", token, managerIP+":2377")
	wait(t, time.Minute, func() (string, error) {
		output, err := command(10*time.Second, "docker", "-H", manager, "node", "inspect", workerName, "--format", "{{.Status.State}}")
		if err != nil || strings.TrimSpace(output) != "ready" {
			return output, fmt.Errorf("worker is not ready: %w", err)
		}
		return output, nil
	})
	dock(t, time.Minute, "-H", manager, "node", "update", "--label-add", "com.microstacks.runtime.docker.endpoint="+worker, workerName)
	return testbed{manager: manager, worker: worker, managerName: managerName, workerName: workerName}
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
