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

func TestStackHubDeployment(t *testing.T) {
	listing := os.Getenv("MICROSTACKS_E2E_STACKHUB_URL")
	if os.Getenv("MICROSTACKS_E2E") != "1" || listing == "" {
		t.Skip("set MICROSTACKS_E2E=1 and MICROSTACKS_E2E_STACKHUB_URL to use a live public StackHub fixture")
	}
	source := os.Getenv("MICROSTACKS_E2E_STACKHUB_SOURCE")
	if !strings.HasPrefix(source, "https://github.com/") || !strings.Contains(source, "?ref=") {
		t.Fatal("set MICROSTACKS_E2E_STACKHUB_SOURCE to the expected pinned GitHub URL")
	}
	binary := build(t)
	image := bootstrap(t)
	cluster := provision(t, image)
	run := runner{binary: binary, directory: t.TempDir(), environment: append(os.Environ(),
		"MICROSTACKS_HOST="+cluster.manager, "MICROSTACKS_OVERLAY_IMAGE="+image)}
	domain := fmt.Sprintf("stackhub-%d.microstacks.local", time.Now().UnixNano())
	t.Cleanup(func() { _, _ = run.execute(2*time.Minute, "kill", "-r", domain) })

	run.expect(t, 5*time.Minute, "deploy", listing, domain)
	services := strings.Fields(dock(t, time.Minute, "-H", cluster.manager, "service", "ls", "-q",
		"--filter", "label=com.microstacks.vector.map="+domain, "--filter", "label=com.microstacks.block.type=gateway"))
	if len(services) != 1 {
		t.Fatalf("expected one router, found %d", len(services))
	}
	location := dock(t, time.Minute, "-H", cluster.manager, "service", "inspect", "-f",
		`{{index .Spec.Labels "com.microstacks.vector.stack"}}`, services[0])
	if strings.TrimSpace(location) != source {
		t.Fatalf("deployed source = %q, want %q", location, source)
	}
	address := advertised(t, cluster.managerName, domain)
	edgeRequest(t, cluster.managerName, domain, address, "/", "")
}
