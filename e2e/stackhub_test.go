// Copyright 2026 Infranet Technologies, PBC
// Author: Ashish Thakwani
// SPDX-License-Identifier: BUSL-1.1
// Change Date: Four years after first public distribution of this version under BUSL-1.1.
// Change License: MPL-2.0 (see LICENSE).

package e2e

import (
	"fmt"
	"os"
	"regexp"
	"strings"
	"testing"
	"time"
)

const wordpressLink = "https://github.com/microstacks/wordpress?ref=024bb6bac6524ec8ebb886251314ae52257dc263"

func TestDirectGitHubDeployment(t *testing.T) {
	if os.Getenv("MICROSTACKS_E2E") != "1" {
		t.Skip("set MICROSTACKS_E2E=1 to deploy a public GitHub fixture")
	}
	const repo = "github.com/microstacks/wordpress"
	source := deployRemoteWordPress(t, repo, "direct-github")
	if !regexp.MustCompile(`^https://github\.com/microstacks/wordpress\?ref=[0-9a-f]{40}$`).MatchString(source) {
		t.Fatalf("deployed source = %q, want GitHub URL pinned to a commit", source)
	}
}

func TestStackHubDeployment(t *testing.T) {
	listing := os.Getenv("MICROSTACKS_E2E_STACKHUB_URL")
	if os.Getenv("MICROSTACKS_E2E") != "1" || listing == "" {
		t.Skip("set MICROSTACKS_E2E=1 and MICROSTACKS_E2E_STACKHUB_URL to use a live public StackHub fixture")
	}
	source := os.Getenv("MICROSTACKS_E2E_STACKHUB_SOURCE")
	if !strings.HasPrefix(source, "https://github.com/") || !strings.Contains(source, "?ref=") {
		t.Fatal("set MICROSTACKS_E2E_STACKHUB_SOURCE to the expected pinned GitHub URL")
	}
	if actual := deployRemoteWordPress(t, listing, "stackhub"); actual != source {
		t.Fatalf("deployed source = %q, want %q", actual, source)
	}
}

func deployRemoteWordPress(t *testing.T, source, name string) string {
	t.Helper()
	binary := build(t)
	image := bootstrap(t)
	cluster := provision(t, image)
	prefetch(t, cluster, "caddy:2", "mysql:9.7.1", "wordpress:7.0.2")
	environment := append(os.Environ(), "MICROSTACKS_HOST="+cluster.manager, "MICROSTACKS_OVERLAY_IMAGE="+image)
	if token := os.Getenv("MICROSTACKS_E2E_GITHUB_TOKEN"); token != "" {
		environment = append(environment, "MICROSTACKS_GITHUB_TOKEN="+token)
	}
	run := runner{binary: binary, directory: t.TempDir(), environment: environment}
	domain := fmt.Sprintf("%s-%d.microstacks.local", name, time.Now().UnixNano())
	t.Cleanup(func() { _, _ = run.execute(2*time.Minute, "kill", "-r", domain) })

	run.expect(t, 5*time.Minute, "deploy", source, domain)
	services := strings.Fields(dock(t, time.Minute, "-H", cluster.manager, "service", "ls", "-q",
		"--filter", "label=com.microstacks.vector.map="+domain, "--filter", "label=com.microstacks.block.type=gateway"))
	if len(services) != 1 {
		t.Fatalf("expected one router, found %d", len(services))
	}
	location := dock(t, time.Minute, "-H", cluster.manager, "service", "inspect", "-f",
		`{{index .Spec.Labels "com.microstacks.vector.stack"}}`, services[0])
	address := advertised(t, cluster.managerName, domain)
	edgeRequest(t, cluster.managerName, domain, address, "/wp-admin/install.php", "WordPress")
	return strings.TrimSpace(location)
}
