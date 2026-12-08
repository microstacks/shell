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

	"github.com/microstacks/stack/pack"
)

func TestPrivateRESTReadiness(t *testing.T) {
	if os.Getenv("MICROSTACKS_E2E") != "1" {
		t.Skip("requires Docker Swarm")
	}
	binary := build(t)
	image := bootstrap(t)
	cluster := provision(t, image)
	prefetch(t, cluster, "alpine:3.22", "caddy:2")
	env := append(os.Environ(), "MICROSTACKS_HOST="+cluster.manager, "MICROSTACKS_OVERLAY_IMAGE="+image)
	current := example(t, binary, env, "rest-readiness")
	current.domain = current.control + ".microstacks.local"
	defer current.cleanup()
	run := current.run
	run.expect(t, time.Minute, "map", "caddy:2", current.control,
		"--", "caddy", "reverse-proxy", "--from", ":80", "--to", "127.0.0.1:80")
	run.expect(t, time.Minute, "mount", "--env", "NAME=web", "--endpoint", "3000/tcp", "alpine:3.22", current.control+"/",
		"--", "sh", "-ec", `until wget -qO- -T 2 http://127.0.0.1:8006/health/ready | grep -q 'rest /health/ready'; do sleep 1; done; `+server(3000, false))
	run.expect(t, time.Minute, "mount", "--env", "NAME=rest", "--endpoint", "8006/tcp", "alpine:3.22", current.control+"/rest",
		"--", "sh", "-ec", `while [ ! -f /tmp/allow-rest ]; do sleep 1; done; `+server(8006, false))
	// Match AutoGPT's published manifest: a service link on the component's
	// native port, not the inherited public HTTP port used by CLI import.
	linkDir := filepath.Join(run.directory, current.control, "rest-api")
	if err := os.Mkdir(linkDir, 0755); err != nil {
		t.Fatal(err)
	}
	link, err := json.Marshal(pack.File{
		Version:   1,
		Type:      "service",
		Name:      "rest-api",
		Path:      "/rest-api",
		Rank:      2,
		Image:     pack.Image{Name: "alpine", Version: "3.22"},
		Endpoints: []pack.Endpoint{{Port: 8006, Protocol: "tcp"}},
		Labels:    map[string]string{"com.microstacks.block.link.port": "8006"},
		Link:      current.control + "/rest",
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(linkDir, pack.Block), link, 0644); err != nil {
		t.Fatal(err)
	}
	run.expect(t, 5*time.Minute, "deploy", current.control, "0.0.0.0")
	waitRunning(t, run, current.domain, 3)
	address := strings.TrimSpace(dock(t, time.Minute, "inspect", "-f", "{{range .NetworkSettings.Networks}}{{.IPAddress}}{{end}}", cluster.managerName))
	if output, err := command(10*time.Second, "docker", "exec", cluster.managerName, "wget", "-qO-", "-T", "3", "http://"+address+"/signup"); err == nil {
		t.Fatalf("signup was served before the private REST endpoint was ready: %s", output)
	}
	rest := container(t, cluster.manager, current.domain, "/rest", "component", 1)
	dock(t, time.Minute, "-H", cluster.manager, "exec", rest, "touch", "/tmp/allow-rest")
	web := container(t, cluster.manager, current.domain, "/", "component", 1)
	eventually(t, cluster.manager, web, "rest /health/ready", time.Minute, "wget", "-qO-", "-T", "5", "http://127.0.0.1:8006/health/ready")
	edgeRequest(t, cluster.managerName, address, address, "/signup", "web /signup")
	edgeRequest(t, cluster.managerName, address, address, "/rest/health/ready", "rest /health/ready")
}
