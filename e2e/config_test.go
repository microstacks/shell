// Copyright 2026 Infranet Technologies, PBC
// Author: Ashish Thakwani
// SPDX-License-Identifier: BUSL-1.1
// Change Date: Four years after first public distribution of this version under BUSL-1.1.
// Change License: MPL-2.0 (see LICENSE).

package e2e

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/microstacks/stack/block"
	"github.com/microstacks/stack/pack"
)

func TestSwarmConfigFiles(t *testing.T) {
	if os.Getenv("MICROSTACKS_E2E") != "1" {
		t.Skip("requires Docker Swarm")
	}
	binary := build(t)
	image := bootstrap(t)
	cluster := provision(t, image)
	prefetch(t, cluster, "alpine:3.22", "caddy:2")
	env := append(os.Environ(), "MICROSTACKS_HOST="+cluster.manager, "MICROSTACKS_OVERLAY_IMAGE="+image)
	current := example(t, binary, env, "config-files")
	t.Cleanup(current.cleanup)
	run := current.run
	root := filepath.Join(run.directory, current.control)
	if err := os.MkdirAll(filepath.Join(root, "config"), 0755); err != nil {
		t.Fatal(err)
	}
	write := func(name, data string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(root, filepath.FromSlash(name)), []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
	}
	write(".stack", `{
		"version":1,"type":"gateway","image":{"name":"caddy","version":"2"},
		"command":["caddy"],"args":["run","--config","/etc/caddy/Caddyfile","--adapter","caddyfile"],
		"endpoints":[{"port":80,"protocol":"tcp"}],
		"configs":[{"source":"./config/Caddyfile","target":"/etc/caddy/Caddyfile"}]
	}`)
	write("config/Caddyfile", ":80 {\n\trespond /router router-config\n}\n")
	write("config/app.txt", "initial-config\n")
	run.expect(t, time.Minute, "mount", "alpine:3.22", current.control+"/", "--", "sleep", "600")
	encoded, err := os.ReadFile(filepath.Join(root, pack.Block))
	if err != nil {
		t.Fatal(err)
	}
	manifest, err := pack.Decode(encoded)
	if err != nil {
		t.Fatal(err)
	}
	manifest.Configs = []block.FileConfig{{Source: "./config/app.txt", Target: "/run/app-config.txt"}}
	encoded, err = json.Marshal(manifest)
	if err != nil {
		t.Fatal(err)
	}
	write(pack.Block, string(encoded))
	run.expect(t, 5*time.Minute, "deploy", current.control, current.domain)
	services := strings.Fields(dock(t, time.Minute, "-H", cluster.manager, "service", "ls", "-q",
		"--filter", "label=com.microstacks.vector.map="+current.domain, "--filter", "label=com.microstacks.block.type=component"))
	if len(services) != 1 {
		t.Fatalf("expected one config consumer, got %v", services)
	}
	service := strings.TrimSpace(dock(t, time.Minute, "-H", cluster.manager, "service", "inspect", "-f", "{{.ID}}", services[0]))
	t.Cleanup(func() {
		if t.Failed() {
			for _, action := range [][]string{{"ps", "--no-trunc"}, {"logs", "--tail", "20"}} {
				args := append([]string{"-H", cluster.manager, "service"}, action...)
				output, _ := command(10*time.Second, "docker", append(args, service)...)
				t.Log(output)
			}
		}
	})
	address := advertised(t, cluster.managerName, current.domain)
	edgeRequest(t, cluster.managerName, current.domain, address, "/router", "router-config")
	configID := func() string {
		t.Helper()
		const format = `{{range .Spec.TaskTemplate.ContainerSpec.Configs}}{{.ConfigID}} {{.File.Name}} {{printf "%04o" .File.Mode}}{{end}}`
		fields := strings.Fields(dock(t, time.Minute, "-H", cluster.manager, "service", "inspect", "-f", format, service))
		if len(fields) != 3 || fields[1] != "/run/app-config.txt" || fields[2] != "0444" {
			t.Fatalf("expected a read-only config reference, got %v", fields)
		}
		return fields[0]
	}
	before := configID()
	task := container(t, cluster.manager, current.domain, "/", "component", 1)
	eventually(t, cluster.manager, task, "initial-config", time.Minute, "cat", "/run/app-config.txt")
	t.Log("The router and component read their initial mounted configs")
	run.expect(t, time.Minute, "diff", current.domain)
	write("config/app.txt", "updated-config\n")
	run.reject(t, time.Minute, "diff", current.domain)
	run.expect(t, 5*time.Minute, "upgrade", current.domain+"/1")
	replacement(t, cluster.manager, service, task)
	updated := container(t, cluster.manager, current.domain, "/", "component", 1)
	eventually(t, cluster.manager, updated, "updated-config", time.Minute, "cat", "/run/app-config.txt")
	if after := configID(); after == before {
		t.Fatalf("config upgrade reused the original config ID %q", after)
	}
	dock(t, time.Minute, "-H", cluster.manager, "config", "inspect", before)
	run.expect(t, time.Minute, "diff", current.domain)
	t.Log("The replacement task read the updated config, and the original config was retained")
}
