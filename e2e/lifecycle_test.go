// Copyright 2026 Infranet Technologies, PBC
// Author: Ashish Thakwani
// SPDX-License-Identifier: BUSL-1.1
// Change Date: Four years after first public distribution of this version under BUSL-1.1.
// Change License: MPL-2.0 (see LICENSE).

package e2e

import (
	"encoding/json"
	"fmt"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func drift(t *testing.T, binary string, environment []string) {
	t.Helper()
	current := example(t, binary, environment, "drift")
	defer current.cleanup()
	run, domain := current.run, current.domain
	run.expect(t, time.Minute, "map", "caddy:2", current.control)
	run.expect(t, time.Minute, "mount", "alpine:3.22", current.control+"/", "--", "sleep", "infinity")
	run.expect(t, time.Minute, "import", "redis:alpine", current.control+"/old")
	current.stage()
	run.expect(t, time.Minute, "rm", current.control+"/old")
	run.expect(t, time.Minute, "import", "redis:alpine", current.control+"/new")

	output := run.reject(t, time.Minute, "diff", "--json", domain)
	var report struct {
		Changes []struct {
			Status string `json:"status"`
			Vector string `json:"vector"`
		} `json:"changes"`
	}
	if err := json.Unmarshal([]byte(output), &report); err != nil {
		t.Fatalf("invalid diff JSON: %v\n%s", err, output)
	}
	want := map[string]string{domain + "/old/1": "orphaned", domain + "/new/1": "missing"}
	for _, change := range report.Changes {
		if change.Status == want[change.Vector] {
			delete(want, change.Vector)
		}
	}
	if len(want) != 0 {
		t.Fatalf("missing expected changes %v in:\n%s", want, output)
	}
}

func links(t *testing.T, binary string, environment []string) {
	t.Helper()
	current := example(t, binary, environment, "links")
	run := current.run
	run.expect(t, time.Minute, "map", "redis:alpine", "wordpress")
	run.expect(t, time.Minute, "import", "redis:alpine", "wordpress/")
	for _, consumer := range []string{"first", "second"} {
		run.expect(t, time.Minute, "map", "caddy:2", consumer)
		run.expect(t, time.Minute, "mount", "alpine:3.22", consumer+"/", "--", "sleep", "infinity")
	}

	if !t.Run("RouterReferences", func(t *testing.T) {
		for _, consumer := range []string{"first", "second"} {
			run.expect(t, time.Minute, "import", wordpressLink, consumer+"/provider")
			listing := run.expect(t, time.Minute, "ls", "-r", consumer)
			contains(t, listing, consumer+"/provider -> "+wordpressLink)
		}
		run.reject(t, time.Minute, "import", "./wordpress/nested", "first/invalid")
		run.reject(t, time.Minute, "import", "./wordpress", "first/invalid")
	}) {
		return
	}
	t.Run("DoesNotDeployProvider", func(t *testing.T) {
		domain := current.domain
		defer current.cleanup()
		run.expect(t, 3*time.Minute, "deploy", "--stage", "first", domain)
		listing := run.expect(t, time.Minute, "ps", "-r")
		contains(t, listing, domain+"/1")
		contains(t, listing, "unbound")
		contains(t, listing, domain+"/provider")
		if strings.Contains(listing, domain+"/provider/1") {
			t.Fatalf("staging materialized the separate provider:\n%s", listing)
		}
	})
	t.Run("RemovePublicLink", func(t *testing.T) {
		run.reject(t, time.Minute, "rm", "-l", "first")
		run.expect(t, time.Minute, "rm", "-r", "-l", "first")
		run.expect(t, time.Minute, "inspect", "wordpress")
		run.expect(t, time.Minute, "rm", "-r", "-l", "second")
		run.expect(t, time.Minute, "inspect", "wordpress")
	})
	t.Run("SelfLink", func(t *testing.T) {
		run.expect(t, time.Minute, "map", "caddy:2", "cycle")
		run.expect(t, time.Minute, "mount", "alpine:3.22", "cycle/", "--", "sleep", "infinity")
		run.expect(t, time.Minute, "import", "redis:alpine", "cycle/redis")
		run.expect(t, time.Minute, "import", "./cycle/redis", "cycle/redis/peer")
		run.reject(t, time.Minute, "import", "cycle/redis", "cycle/redis")
		run.expect(t, time.Minute, "import", "./cycle/redis", "cycle/redis")
		contains(t, run.expect(t, time.Minute, "ls", "-r", "cycle"), "cycle/redis/peer -> ..")
		folder := filepath.Join(run.directory, "cycle")
		clone := filepath.Join(t.TempDir(), "renamed checkout")
		for _, args := range [][]string{
			{"init", "-q"}, {"add", "."},
			{"-c", "user.name=Fixture", "-c", "user.email=fixture@example.com", "-c", "commit.gpgSign=false", "commit", "-qm", "fixture"},
			{"clone", "-q", folder, clone},
		} {
			cmd := exec.Command("git", args...)
			cmd.Dir = folder
			if out, err := cmd.CombinedOutput(); err != nil {
				t.Fatalf("git %v: %v\n%s", args, err, out)
			}
		}
		renamed := run
		renamed.directory = clone
		contains(t, renamed.expect(t, time.Minute, "ls", "-r", "."), "renamed checkout/redis/peer -> ..")
		domain := "cycle-" + current.domain
		t.Cleanup(func() { _, _ = run.execute(2*time.Minute, "kill", "-r", domain) })
		renamed.expect(t, 3*time.Minute, "deploy", "--stage", ".", domain)
		listing := run.expect(t, time.Minute, "ps", "docker://"+domain+"/redis/peer")
		contains(t, listing, domain+"/redis/peer -> "+domain+"/redis")
		if strings.Contains(listing, "docker://") {
			t.Fatalf("dependency link includes a runtime prefix:\n%s", listing)
		}
		run.expect(t, time.Minute, "rm", "-r", "cycle")
	})
}

func inventory(t *testing.T, binary string, environment []string, cluster testbed) {
	t.Helper()
	current := example(t, binary, environment, "inventory")
	current.domain = current.control + ".microstacks.local"
	defer current.cleanup()
	run, domain := current.run, current.domain
	run.reject(t, time.Minute, "scale", domain+"/")
	run.expect(t, time.Minute, "map", "caddy:2", current.control)
	run.expect(t, time.Minute, "mount", "alpine:3.22", current.control+"/", "--", "sh", "-c", "echo inventory-component; sleep infinity")
	run.reject(t, time.Minute, "deploy", current.control, "inventory.example.com")
	contains(t, run.expect(t, 5*time.Minute, "deploy", current.control), "docker://"+domain)
	waitRunning(t, run, domain, 2)
	run.reject(t, time.Minute, "deploy", "--stage", current.control, domain)

	t.Run("RecursiveListing", func(t *testing.T) {
		listing := run.expect(t, time.Minute, "ps", domain)
		contains(t, listing, domain)
		if strings.Contains(listing, domain+"/1") {
			t.Fatalf("nonrecursive ps includes the root component:\n%s", listing)
		}
		listing = run.expect(t, time.Minute, "ps", "-r", domain)
		parent := strings.Index(listing, domain)
		child := strings.Index(listing, domain+"/1")
		if parent < 0 || child <= parent {
			t.Fatalf("router should precede the root component:\n%s", listing)
		}
		contains(t, run.expect(t, time.Minute, "ps", "-r"), domain+"/1")
	})
	t.Run("LogTargets", func(t *testing.T) {
		for _, target := range [][]string{{domain + "/"}, {domain + "/1"}, {"-r", domain}} {
			arguments := append([]string{"logs"}, target...)
			wait(t, time.Minute, func() (string, error) {
				output, err := run.execute(15*time.Second, arguments...)
				if err != nil || !strings.Contains(output, "inventory-component") {
					return output, fmt.Errorf("no component output for %v: %v", target, err)
				}
				return output, nil
			})
		}
		run.expect(t, time.Minute, "logs", domain)
		run.reject(t, time.Minute, "logs", current.control)
	})
	t.Run("CurrentTaskStatus", func(t *testing.T) {
		root := container(t, cluster.manager, domain, "/", "component", 1)
		service := owner(t, cluster.manager, root)
		dock(t, time.Minute, "-H", cluster.manager, "kill", root)
		replacement(t, cluster.manager, service, root)
		tasks := dock(t, time.Minute, "-H", cluster.manager, "service", "ps", "--format", "{{.CurrentState}}", service)
		contains(t, tasks, "Failed")
		listing := waitRunning(t, run, domain+"/1", 1)
		if strings.Contains(listing, "failed") {
			t.Fatalf("ps reports a historical failure as current:\n%s", listing)
		}
	})
	t.Run("IndependentRemoval", func(t *testing.T) {
		run.expect(t, time.Minute, "scale", domain+"/")
		run.reject(t, time.Minute, "kill", domain+"/")
		run.expect(t, time.Minute, "kill", domain+"/2")
		contains(t, run.expect(t, time.Minute, "ps", "-r", domain), domain+"/1")
		run.expect(t, time.Minute, "rm", "-r", current.control)
		contains(t, run.expect(t, time.Minute, "ps", "-r", domain), domain+"/1")
		run.expect(t, time.Minute, "kill", "-r", domain)
		run.reject(t, time.Minute, "ps", domain)
	})
}

func contains(t *testing.T, output, expected string) {
	t.Helper()
	if !strings.Contains(output, expected) {
		t.Fatalf("output does not contain %q:\n%s", expected, output)
	}
}
