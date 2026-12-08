// Copyright 2026 Infranet Technologies, PBC
// Author: Ashish Thakwani
// SPDX-License-Identifier: BUSL-1.1
// Change Date: Four years after first public distribution of this version under BUSL-1.1.
// Change License: MPL-2.0 (see LICENSE).

package e2e

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func startup(t *testing.T, binary string, environment []string, cluster testbed) {
	t.Helper()
	t.Run("DisabledImageHealthcheck", func(t *testing.T) {
		current := example(t, binary, environment, "health")
		defer current.cleanup()
		run, domain := current.run, current.domain
		steps := checks{t: t, run: run}
		const image = "127.0.0.1:1/microstacks/alpha-health:latest"
		steps.step("Build failing-health image", func(t *testing.T) {
			directory := t.TempDir()
			const dockerfile = "FROM alpine:3.22\nHEALTHCHECK --interval=1s --timeout=1s --retries=1 CMD exit 1\nCMD [\"sleep\", \"infinity\"]\n"
			if err := os.WriteFile(filepath.Join(directory, "Dockerfile"), []byte(dockerfile), 0600); err != nil {
				t.Fatal(err)
			}
			dock(t, 3*time.Minute, "-H", cluster.manager, "build", "-t", image, directory)
		})
		steps.command("Map runtime domain", "map", "caddy:2", current.control)
		steps.command("Mount failing-health component with disabled healthcheck", "mount", "image://"+image, current.control+"/")
		steps.command("Stage health-check Vector Map", "deploy", "--stage", current.control, domain)
		steps.command("Snap runtime domain", "snap", "-r", domain)
		steps.step("Disabled healthcheck reaches Swarm spec", func(t *testing.T) {
			root := container(t, cluster.manager, domain, "/", "component", 1)
			service := owner(t, cluster.manager, root)
			policy := dock(t, time.Minute, "-H", cluster.manager, "service", "inspect", "-f", "{{json .Spec.TaskTemplate.ContainerSpec.Healthcheck.Test}}", service)
			if strings.TrimSpace(policy) != `["NONE"]` {
				t.Fatalf("healthcheck = %s, want NONE", policy)
			}
		})
		steps.step("Disabled-healthcheck component remains running", func(t *testing.T) {
			root := container(t, cluster.manager, domain, "/", "component", 1)
			time.Sleep(3 * time.Second)
			if replacement := container(t, cluster.manager, domain, "/", "component", 1); replacement != root {
				t.Fatalf("failing image healthcheck replaced %s with %s", root, replacement)
			}
		})
	})
	t.Run("ImagePullRetry", func(t *testing.T) {
		current := example(t, binary, environment, "pull")
		defer current.cleanup()
		run, domain := current.run, current.domain
		const stock = "alpine:3.22"
		const image = "127.0.0.1:1/microstacks/alpha-pull:latest"
		dock(t, 2*time.Minute, "-H", cluster.manager, "pull", stock)
		dock(t, time.Minute, "-H", cluster.manager, "tag", stock, image)
		run.expect(t, time.Minute, "map", image, current.control, "--", "sleep", "infinity")
		current.stage()
		dock(t, time.Minute, "-H", cluster.manager, "image", "rm", image)

		output := run.reject(t, 3*time.Minute, "snap", domain)
		contains(t, output, "pull "+image+" on node")
		contains(t, run.expect(t, time.Minute, "ps", domain), "staged")

		dock(t, time.Minute, "-H", cluster.manager, "tag", stock, image)
		output = run.expect(t, 3*time.Minute, "snap", domain)
		contains(t, output, "Using target-local image after pull failed: "+image)
		waitRunning(t, run, domain, 1)
	})

	t.Run("Readiness", func(t *testing.T) {
		current := example(t, binary, environment, "require")
		defer current.cleanup()
		run, domain := current.run, current.domain
		run.expect(t, time.Minute, "map", "caddy:2", current.control)
		run.expect(t, time.Minute, "mount", "--require", "127.0.0.1:6379", "alpine:3.22", current.control+"/", "--", "sh", "-c", "touch /tmp/workload-started; sleep infinity")
		run.expect(t, time.Minute, "import", "redis:alpine", current.control+"/redis")
		current.stage()
		run.expect(t, 3*time.Minute, "snap", domain+"/1")
		root := container(t, cluster.manager, domain, "/", "component", 1)
		dock(t, time.Minute, "-H", cluster.manager, "exec", root, "test", "!", "-e", "/tmp/workload-started")
		run.expect(t, 3*time.Minute, "snap", domain+"/redis/1")
		wait(t, time.Minute, func() (string, error) {
			return command(10*time.Second, "docker", "-H", cluster.manager, "exec", root, "test", "-e", "/tmp/workload-started")
		})
		router := dock(t, time.Minute, "-H", cluster.manager, "service", "ls",
			"--filter", "label=com.microstacks.vector.map="+domain,
			"--filter", "label=com.microstacks.block.type=gateway", "--format", "{{.Replicas}}")
		if strings.TrimSpace(router) != "0/0" {
			t.Fatalf("the router should still be staged after dependency readiness, got %q", router)
		}
	})

	t.Run("OneShot", func(t *testing.T) {
		current := example(t, binary, environment, "one-shot")
		defer current.cleanup()
		run, domain := current.run, current.domain
		run.expect(t, time.Minute, "map", "caddy:2", current.control)
		run.expect(t, time.Minute, "import", "--no-restart", "--command", "sh", "--arguments", "-c", "--arguments", "while [ ! -e /tmp/finish ]; do sleep 1; done; exit 13", "image://alpine:3.22", current.control+"/")
		current.stage()
		run.expect(t, 3*time.Minute, "snap", domain+"/1")
		root := container(t, cluster.manager, domain, "/", "service", 1)
		service := owner(t, cluster.manager, root)
		policy := dock(t, time.Minute, "-H", cluster.manager, "service", "inspect", "-f", "{{.Spec.TaskTemplate.RestartPolicy.Condition}}", service)
		if strings.TrimSpace(policy) != "none" {
			t.Fatalf("restart policy = %q, want none", policy)
		}
		dock(t, time.Minute, "-H", cluster.manager, "exec", root, "touch", "/tmp/finish")
		wait(t, time.Minute, func() (string, error) {
			output, err := command(10*time.Second, "docker", "-H", cluster.manager, "service", "ps", "--no-trunc", "--format", "{{.CurrentState}} {{.Error}}", service)
			if err != nil || !strings.Contains(output, "Failed") || !strings.Contains(output, "(13)") {
				return output, fmt.Errorf("waiting for failed one-shot task: %v", err)
			}
			return output, nil
		})
		if tasks := strings.Fields(dock(t, time.Minute, "-H", cluster.manager, "service", "ps", "-q", service)); len(tasks) != 1 {
			t.Fatalf("one-shot restarted: tasks = %v", tasks)
		}
	})
}
