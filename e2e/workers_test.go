// Copyright 2026 Infranet Technologies, PBC
// Author: Ashish Thakwani
// SPDX-License-Identifier: BUSL-1.1
// Change Date: Four years after first public distribution of this version under BUSL-1.1.
// Change License: MPL-2.0 (see LICENSE).

package e2e

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

func workers(t *testing.T, binary string, environment []string, cluster testbed) {
	t.Helper()
	current := example(t, binary, environment, "worker-maps")
	steps := checks{t: t, run: current.run}
	stack := current.control
	steps.command("Map worker placement domain", "map", "caddy:2", stack, "--", "caddy", "reverse-proxy", "--from", ":80", "--to", "127.0.0.1:80")
	steps.command("Mount worker placement root", "mount", "--env", "NAME=worker-root", "--endpoint", "4127/tcp", "--command", "sh", "--arguments", "-c", "--arguments", server(4127, false), "alpine:3.22", stack+"/")
	steps.command("Mount nested worker placement component", "mount", "--env", "NAME=worker-nested", "--endpoint", "4128/tcp", "--command", "sh", "--arguments", "-c", "--arguments", server(4128, false), "alpine:3.22", stack+"/nested")

	var maps []string
	for index, worker := range cluster.workers {
		number := index + 1
		mapping := fmt.Sprintf("worker-%d-%s", number, current.domain)
		maps = append(maps, mapping)
		t.Cleanup(func() { _, _ = current.run.execute(time.Minute, "kill", "-r", mapping) })
		var id string
		steps.step(fmt.Sprintf("Resolve worker %d node identity", number), func(t *testing.T) {
			id = strings.TrimSpace(dock(t, time.Minute, "-H", worker.endpoint, "info", "--format", "{{.Swarm.NodeID}}"))
			if id == "" {
				t.Fatal("worker has no Swarm node ID")
			}
		})
		steps.command(fmt.Sprintf("Stage vector map %d for worker %d", number, number), "deploy", "--stage", stack, mapping)
		steps.includes(fmt.Sprintf("Vector map %d has deterministic identity", number), "Vector map staged: "+mapping)
		steps.command(fmt.Sprintf("Snap vector map %d to worker %d", number, number), "snap", "-r", mapping, worker.name)
		for _, vector := range []struct{ name, kind, path, target string }{
			{"router", "gateway", mapping, mapping},
			{"root", "component", "/", mapping + "/1"},
			{"nested", "component", "/nested", mapping + "/nested/1"},
		} {
			steps.running(fmt.Sprintf("Wait for worker %d %s vector", number, vector.name), vector.target, 1)
			steps.step(fmt.Sprintf("Worker %d %s targets its node", number, vector.name), func(t *testing.T) {
				index := 1
				if vector.kind == "gateway" {
					index = number
				}
				instance := container(t, cluster.manager, mapping, vector.path, vector.kind, index)
				service := owner(t, worker.endpoint, instance)
				constraints := dock(t, time.Minute, "-H", cluster.manager, "service", "inspect", "-f", "{{json .Spec.TaskTemplate.Placement.Constraints}}", service)
				contains(t, constraints, "node.id=="+id)
			})
		}
		steps.step(fmt.Sprintf("Worker %d root reaches its nested vector", number), func(t *testing.T) {
			root := container(t, cluster.manager, mapping, "/", "component", 1)
			request(t, worker.endpoint, root, "/nested/check", "worker-nested /check")
		})
	}
	steps.command("Scale only the first worker vector map", "scale", maps[0]+"/")
	steps.command("List first worker vector map after scaling", "ps", "-r", maps[0])
	steps.includes("First worker vector map contains root vector two", maps[0]+"/2")
	steps.command("List second worker vector map after first map scaling", "ps", "-r", maps[1])
	steps.excludes("Second worker vector map remains independent", maps[1]+"/2")
}
