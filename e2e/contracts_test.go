// Copyright 2026 Infranet Technologies, PBC
// Author: Ashish Thakwani
// SPDX-License-Identifier: BUSL-1.1
// Change Date: Four years after first public distribution of this version under BUSL-1.1.
// Change License: MPL-2.0 (see LICENSE).

package e2e

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

func basic(t *testing.T, binary string, environment []string, cluster testbed) {
	t.Helper()
	current := example(t, binary, environment, "basic")
	defer current.cleanup()
	stack, domain := current.control, current.domain
	steps := checks{t: t, run: current.run}
	const volume = "alpha-basic-mysql"

	steps.command("Map domain", "map", "caddy:2", stack)
	steps.reject("Reject root snap before root block exists", "snap", domain+"/")
	steps.reject("Reject child mount before root block exists", "mount", "nginx:alpine", stack+"/hello")
	steps.command("Mount root block", "mount", "nginx:alpine", stack+"/")
	steps.command("Import service block", "import", "--volume", volume+":/var/lib/mysql", "--env", "MYSQL_ROOT_PASSWORD=alpha", "mysql:8.4", stack+"/mysql")
	steps.command("Mount component block", "mount", "nginx:alpine", stack+"/hello")
	steps.command("Stage basic Vector Map", "deploy", "--stage", stack, domain)
	steps.command("Snap domain gateway vector", "snap", domain)
	steps.command("List gateway vectors", "ps", domain)
	steps.includes("Gateway vector is listed without a runtime prefix", " "+domain+"\n")
	steps.includes("Gateway vector uses gateway image", "caddy:2")
	steps.excludes("Non-recursive Vector Map omits root vector", domain+"/1")
	steps.excludes("Non-recursive Vector Map omits service vector", domain+"/mysql/1")
	steps.excludes("Non-recursive Vector Map omits component vector", domain+"/hello/1")
	steps.command("Snap root vector", "snap", domain+"/1")
	steps.running("Wait for root vector", domain+"/1", 1)
	steps.command("Snap service vector", "snap", domain+"/mysql/1")
	steps.running("Wait for service vector", domain+"/mysql/1", 1)
	steps.command("Snap component vector", "snap", domain+"/hello/1")
	steps.running("Wait for component vector", domain+"/hello/1", 1)

	steps.command("List Block Stack recursively", "ls", "-r", stack)
	steps.includes("Block Stack shows domain", stack+"\n")
	steps.includes("Block Stack shows root block", stack+"/\n")
	steps.includes("Block Stack shows service block", stack+"/mysql")
	steps.includes("Block Stack shows component block", stack+"/hello")
	steps.matches("Block Stack has expected header", `^TYPE\s+IMAGE\s+HASH\s+BLOCK`)
	steps.command("List all domains recursively", "ls", "-r")
	steps.includes("Global recursive list shows test domain", stack+"\n")
	steps.includes("Global recursive list shows service block", stack+"/mysql")
	steps.command("List Vector Map recursively", "ps", "-r", domain)
	steps.matches("Vector Map has expected header", `^TYPE\s+IMAGE\s+NODE\s+NODEIP\s+STATUS\s+UPTIME\s+VECTOR`)
	steps.includes("Vector Map shows root vector", domain+"/1")
	steps.includes("Vector Map shows service vector", domain+"/mysql/1")
	steps.includes("Vector Map shows component vector", domain+"/hello/1")
	steps.command("List all registered runtime vectors", "ps", "-r")
	steps.includes("Runtime inventory shows test Vector Map", domain)
	steps.step("Captured service vector address", func(t *testing.T) {
		container(t, cluster.manager, domain, "/mysql", "service", 1)
	})

	steps.command("Inspect block JSON", "inspect", stack+"/mysql")
	steps.includes("Inspect block includes service type", `"type": "service"`)
	steps.includes("Inspect block includes volume", `"Source": "`+volume+`"`)
	steps.command("Update block spec", "update", "--label-add", "e2e=true", stack+"/mysql")
	steps.command("Remove Block Stack independently", "rm", "-r", stack)
	steps.command("Vector Map remains after Block Stack removal", "ps", "-r", domain)
	steps.includes("Retained map still contains service vector", domain+"/mysql/1")
	steps.command("Remove basic Vector Map", "kill", "-r", domain)

	steps.command("Map empty domain", "map", "caddy:2", "empty")
	steps.reject("Reject child mount in empty domain", "mount", "nginx:alpine", "empty/hello")
	steps.command("Remove empty domain", "rm", "empty")
}

func serviceRoot(t *testing.T, binary string, environment []string) {
	t.Helper()
	current := example(t, binary, environment, "service-root")
	defer current.cleanup()
	stack, domain := current.control, current.domain
	steps := checks{t: t, run: current.run}
	steps.command("Map single-label service-root domain", "map", "caddy:2", stack)
	steps.command("Import service at domain root", "import", "redis:alpine", stack+"/")
	steps.command("Import child under service root", "import", "alpine:3.22", stack+"/worker", "--", "sleep", "infinity")
	steps.reject("Reject component under service root", "mount", "nginx:alpine", stack+"/admin")
	steps.command("Inspect service root", "inspect", stack+"/")
	steps.includes("Root block is a service", `"type": "service"`)
	steps.excludes("Service root has no HTTP route metadata", "PathPrefix")
	steps.command("List service-root stack", "ls", "-r", stack)
	steps.includes("Service-root stack contains root", stack+"/\n")
	steps.includes("Service-root stack contains child", stack+"/worker")
	steps.command("Deploy service-root vector map", "deploy", "--stage", stack, domain)
	steps.command("Snap service-root stack", "snap", "-r", domain)
	steps.running("Wait for first service-root vector", domain+"/1", 1)
	steps.running("Wait for service-root worker", domain+"/worker/1", 1)
	steps.command("Remove service-root Vector Map", "kill", "-r", domain)
	steps.command("Remove service-root filesystem stack", "rm", "-r", stack)
}

func deployment(t *testing.T, binary string, environment []string, cluster testbed) {
	t.Helper()
	current := example(t, binary, environment, "consumer")
	defer current.cleanup()
	steps := checks{t: t, run: current.run}
	stack, domain := current.control, current.domain
	provider := "provider-" + domain
	t.Cleanup(func() { _, _ = current.run.execute(time.Minute, "kill", "-r", provider) })
	workspace, err := filepath.EvalSymlinks(current.run.directory)
	if err != nil {
		t.Fatal(err)
	}

	steps.command("Map nested deployment dependency", "map", "caddy:2", "nested")
	steps.command("Create nested service root", "import", "nginx:alpine", "nested/")
	steps.command("Map direct deployment dependency", "map", "redis:alpine", "provider")
	steps.command("Create deployment service root", "import", "alpine:3.22", "provider/", "--", "sleep", "infinity")
	steps.command("Create deployment service child", "import", "alpine:3.22", "provider/worker", "--", "sleep", "infinity")
	steps.command("Link nested deployment dependency", "import", "./nested", "provider/nested")
	steps.command("Map deployment application", "map", "caddy:2", stack)
	steps.command("Create deployment component root", "mount", "nginx:alpine", stack+"/")
	steps.command("Link deployment dependency", "import", "./provider", stack+"/database")
	steps.command("Inspect filesystem application router", "inspect", stack)
	steps.excludes("Filesystem router has no deployment IP", "com.microstacks.edge.address")
	steps.command("Inspect private dependency router", "inspect", "provider")
	steps.excludes("Private dependency has no deployment IP", "com.microstacks.edge.address")

	const header = `^TYPE\s+IMAGE\s+HASH\s+BLOCK`
	steps.command("List filesystem application block stack", "ls", "-r", stack)
	steps.includes("Filesystem application contains component root", stack+"/\n")
	steps.includes("Filesystem application retains dependency link", stack+"/database -> "+filepath.Join(workspace, "provider"))
	steps.matches("Filesystem application uses passive Block Stack columns", header)
	steps.excludes("Filesystem application has no vector state", "VECTORS")
	steps.command("List filesystem dependency block stack", "ls", "-r", "provider")
	steps.includes("Filesystem dependency contains service root", "provider/\n")
	steps.includes("Filesystem dependency contains service child", "provider/worker")
	steps.includes("Filesystem dependency retains nested link", "provider/nested -> "+filepath.Join(workspace, "nested"))
	steps.matches("Filesystem dependency uses passive Block Stack columns", header)
	steps.excludes("Filesystem dependency has no vector state", "VECTORS")
	steps.command("List filesystem nested block stack", "ls", "-r", "nested")
	steps.includes("Filesystem nested dependency contains service root", "nested/\n")

	steps.reject("Reject runtime endpoint as deployment domain", "deploy", "--stage", stack, cluster.manager)
	steps.command("Deploy filesystem application vector map", "deploy", "--stage", stack, domain)
	steps.step("Deployment stages one application router", func(t *testing.T) {
		services := strings.Fields(dock(t, time.Minute, "-H", cluster.manager, "service", "ls", "-q", "--filter", "label=com.microstacks.vector.map="+domain, "--filter", "label=com.microstacks.block.type=gateway"))
		if len(services) != 1 {
			t.Fatalf("expected one application router, got %v", services)
		}
	})
	var network string
	steps.step("Deployment stages one application Vector Map network", func(t *testing.T) {
		networks := strings.Fields(dock(t, time.Minute, "-H", cluster.manager, "network", "ls", "-q", "--filter", "label=com.microstacks.vector.map="+domain))
		if len(networks) != 1 {
			t.Fatalf("expected one application network, got %v", networks)
		}
		network = networks[0]
		steps.output = dock(t, time.Minute, "-H", cluster.manager, "network", "inspect", network, "--format", "{{json .Labels}}")
	})
	steps.excludes("Domain Vector Map leaves its IP for the edge to assign", `"com.microstacks.vector.address"`)
	steps.includes("Domain Vector Map records its DNS name", `"com.microstacks.vector.dns":"`+domain+`"`)
	steps.step("Application deployment does not deploy dependency", func(t *testing.T) {
		services := dock(t, time.Minute, "-H", cluster.manager, "service", "ls", "-q", "--filter", "label=com.microstacks.vector.control=provider")
		if strings.TrimSpace(services) != "" {
			t.Fatalf("application created provider services: %s", services)
		}
	})
	steps.step("Application deployment does not deploy transitive dependency", func(t *testing.T) {
		services := dock(t, time.Minute, "-H", cluster.manager, "service", "ls", "-q", "--filter", "label=com.microstacks.vector.control=nested")
		if strings.TrimSpace(services) != "" {
			t.Fatalf("application created transitive provider services: %s", services)
		}
	})
	steps.command("Deploy dependency Vector Map independently", "deploy", "--stage", "provider", provider)
	steps.step("Unbound provider is isolated from consumer", func(t *testing.T) {
		gateway := strings.TrimSpace(dock(t, time.Minute, "-H", cluster.manager, "service", "ls", "-q", "--filter", "label=com.microstacks.vector.map="+provider, "--filter", "label=com.microstacks.block.type=gateway"))
		attachments := dock(t, time.Minute, "-H", cluster.manager, "service", "inspect", gateway, "--format", "{{json .Spec.TaskTemplate.Networks}}")
		if strings.Contains(attachments, network) {
			t.Fatalf("provider joined consumer network: %s", attachments)
		}
	})
	steps.command("Compare filesystem application with vector map", "diff", domain)
	steps.includes("Filesystem application vector map matches", "No differences")
}

func late(t *testing.T, binary string, environment []string, cluster testbed) {
	t.Helper()
	current := example(t, binary, environment, "late")
	defer current.cleanup()
	stack, domain := current.control, current.domain
	second := "second-" + domain
	t.Cleanup(func() { _, _ = current.run.execute(time.Minute, "kill", "-r", second) })
	steps := checks{t: t, run: current.run}
	steps.command("Map incremental Redis dependency", "map", "redis:alpine", "provider")
	steps.command("Map incremental dependency consumer", "map", "caddy:2", stack)
	steps.command("Mount incremental dependency consumer root", "mount", "nginx:alpine", stack+"/")
	steps.command("Deploy incremental dependency consumer", "deploy", "--stage", stack, domain)
	steps.command("Snap incremental dependency consumer", "snap", "-r", domain)
	steps.running("Wait for initial consumer vectors", domain, 2)

	snapshot := func(t *testing.T) []string {
		lines := strings.Fields(dock(t, time.Minute, "-H", cluster.manager, "service", "ls", "-q", "--filter", "label=com.microstacks.vector.map="+domain))
		if len(lines) != 2 {
			t.Fatalf("expected two existing vectors, got %v", lines)
		}
		slices.Sort(lines)
		arguments := append([]string{"-H", cluster.manager, "service", "inspect", "-f", "{{.ID}}/{{.Version.Index}}"}, lines...)
		return strings.Fields(dock(t, time.Minute, arguments...))
	}
	var before, after []string
	steps.step("Capture vectors before late dependency", func(t *testing.T) { before = snapshot(t) })
	steps.command("Add dependency after vectors are running", "import", "./provider", stack+"/redis")
	steps.step("Capture vectors after late dependency", func(t *testing.T) { after = snapshot(t) })
	steps.step("Late dependency leaves existing vectors unchanged", func(t *testing.T) {
		if !slices.Equal(before, after) {
			t.Fatalf("original service IDs or versions changed: %v -> %v", before, after)
		}
	})
	steps.command("Deploy updated consumer Vector Map", "deploy", "--stage", stack, second)
	steps.step("Updated deployment creates connector metadata", func(t *testing.T) {
		links := strings.Fields(dock(t, time.Minute, "-H", cluster.manager, "service", "ls", "-q", "--filter", "label=com.microstacks.vector.map="+second, "--filter", "label=com.microstacks.block.link"))
		if len(links) != 1 {
			t.Fatalf("expected a single declared dependency, got %v", links)
		}
		index := dock(t, time.Minute, "-H", cluster.manager, "service", "inspect", "-f", `{{index .Spec.Labels "com.microstacks.vector.index"}}`, links[0])
		if strings.TrimSpace(index) != "" {
			t.Fatalf("dependency has a vector instance: %q", index)
		}
	})
	steps.step("Dependency deployment leaves consumer vectors unchanged", func(t *testing.T) {
		if deployed := snapshot(t); !slices.Equal(before, deployed) {
			t.Fatalf("original services changed after staging updated map: %v -> %v", before, deployed)
		}
	})
}

func composition(t *testing.T, binary string, environment []string) {
	t.Helper()
	current := example(t, binary, environment, "composition")
	steps := checks{t: t, run: current.run}
	workspace, err := filepath.EvalSymlinks(current.run.directory)
	if err != nil {
		t.Fatal(err)
	}

	steps.command("Map composition source router", "map", "caddy:2", "source")
	steps.command("Mount composition source root", "mount", "nginx:alpine", "source/")
	steps.command("Mount composition source component", "mount", "nginx:alpine", "source/a")
	steps.command("Mount composition source nested component", "mount", "nginx:alpine", "source/a/b")
	steps.command("Import composition source service", "import", "redis:alpine", "source/db")
	steps.command("List composition source", "ls", "-r", "source")
	steps.includes("Source list has router", "source\n")
	steps.includes("Source list has root component", "source/\n")
	steps.includes("Source list has component", "source/a\n")
	steps.includes("Source list has nested component", "source/a/b")
	steps.includes("Source list has service", "source/db")

	steps.command("Map composition target router", "map", "caddy:2", "target")
	steps.command("Mount composition target root", "mount", "alpine:3.22", "target/", "--", "sleep", "infinity")
	steps.command("Mount composition target component parent", "mount", "alpine:3.22", "target/component", "--", "sleep", "infinity")
	steps.command("Import composition target service parent", "import", "alpine:3.22", "target/service", "--", "sleep", "infinity")
	steps.command("List composition target frame", "ls", "-r", "target")
	steps.includes("Target list has root parent", "target/\n")
	steps.includes("Target list has component parent", "target/component")
	steps.includes("Target list has service parent", "target/service")

	steps.command("Map service-root dependency", "map", "image://caddy:2", "provider")
	steps.command("Import service-root dependency", "import", "image://redis:alpine", "provider/")
	steps.command("Import child into service root", "import", "alpine:3.22", "provider/worker", "--", "sleep", "infinity")
	steps.reject("Reject component child in service root", "mount", "nginx:alpine", "provider/admin")
	steps.command("Mount component dependency", "mount", "./source", "target/component/domain")
	steps.command("Import service dependency", "import", "./provider", "target/service/domain")
	steps.reject("Reject nested component dependency", "mount", "./source/a", "target/component/nested")
	steps.reject("Reject nested service dependency", "import", "./provider/worker", "target/service/nested")
	steps.reject("Reject nested block exposed as domain", "map", "./source/a", "invalid")
	steps.command("Expose router as alias", "map", "./source", "alias")
	steps.command("List domain contracts", "ls", "-r", "target")
	steps.includes("Component dependency targets Block Stack path", "target/component/domain -> "+filepath.Join(workspace, "source"))
	steps.includes("Service dependency targets Block Stack path", "target/service/domain -> "+filepath.Join(workspace, "provider"))
	steps.command("Inspect service domain link", "inspect", "target/service/domain")
	steps.includes("Service domain link remains transport", `"type": "service"`)
	steps.command("Remove composition target", "rm", "-r", "target")
	steps.command("Remove composition alias", "rm", "-r", "alias")
	steps.command("Remove composition component source", "rm", "-r", "source")
	steps.command("Remove composition service source", "rm", "-r", "provider")

	steps.command("Map collision router", "map", "caddy:2", "collision")
	steps.command("Mount collision root without endpoint", "mount", "alpine:3.22", "collision/", "--", "sleep", "infinity")
	steps.command("Mount collision component a", "mount", "nginx:alpine", "collision/a")
	steps.command("Mount collision component b", "mount", "nginx:alpine", "collision/b")
	steps.command("List component port multiplexer", "ls", "-r", "collision")
	steps.includes("Collision list has component a", "collision/a")
	steps.includes("Collision list has component b", "collision/b")
	steps.command("Inspect routed port 80 component", "inspect", "collision/a")
	steps.includes("Port 80 matrix component is routed", `"type": "component"`)
	steps.includes("Port 80 matrix component uses port 80", `"port": 80`)
	steps.reject("Reject import with occupied component port", "import", "nginx:alpine", "collision/service")

	steps.command("Map service conflict router", "map", "caddy:2", "conflict")
	steps.command("Mount service conflict root without endpoint", "mount", "alpine:3.22", "conflict/", "--", "sleep", "infinity")
	steps.command("Import service conflict endpoint", "import", "nginx:alpine", "conflict/service")
	steps.command("Inspect transport port 80 import", "inspect", "conflict/service")
	steps.includes("Port 80 matrix import is service", `"type": "service"`)
	steps.includes("Port 80 matrix import uses port 80", `"port": 80`)
	steps.excludes("Port 80 matrix import has no route metadata", "PathPrefix")
	steps.reject("Reject second import with occupied service port", "import", "nginx:alpine", "conflict/second")
	steps.reject("Reject mount with occupied service port", "mount", "nginx:alpine", "conflict/component")
}

func cycles(t *testing.T, binary string, environment []string) {
	t.Helper()
	current := example(t, binary, environment, "cycles")
	steps := checks{t: t, run: current.run}
	workspace, err := filepath.EvalSymlinks(current.run.directory)
	if err != nil {
		t.Fatal(err)
	}

	steps.command("Map self cycle router", "map", "caddy:2", "self")
	steps.command("Mount self cycle root", "mount", "nginx:alpine", "self/")
	steps.command("Mount self cycle component", "mount", "nginx:alpine", "self/a")
	steps.command("Import self cycle service", "import", "redis:alpine", "self/db")
	steps.command("Mount router self link", "mount", "self", "self/router-self")
	steps.command("Mount root self link", "mount", "self/", "self/root-self")
	steps.command("Mount component self link", "mount", "self/a", "self/a/self")
	steps.command("Import service self link", "import", "self/db", "self/db/self")
	steps.command("Export router to itself", "mount", "self", "self")
	steps.command("Export root to itself", "mount", "self/", "self/")
	steps.command("Export component to itself", "mount", "self/a", "self/a")
	steps.command("Import service to itself", "import", "self/db", "self/db")
	steps.command("List self cycle domain", "ls", "-r", "self")
	steps.includes("Self cycle domain still lists root", "self/\n")
	steps.includes("Self cycle domain still lists component", "self/a\n")
	steps.includes("Self cycle domain still lists service", "self/db\n")
	steps.includes("Self cycle domain lists router self link", "self/router-self -> self")
	steps.includes("Self cycle domain normalizes root self link", "self/root-self -> self")
	steps.includes("Self cycle domain lists component self link", "self/a/self -> self/a")
	steps.includes("Self cycle domain lists service self link", "self/db/self -> self/db")
	steps.command("Remove self cycle domain recursively", "rm", "-r", "self")

	steps.command("Map left cycle router", "map", "caddy:2", "left")
	steps.command("Mount left cycle root", "mount", "alpine:3.22", "left/", "--", "sleep", "infinity")
	steps.command("Mount left cycle component", "mount", "nginx:alpine", "left/a")
	steps.command("Import left cycle service", "import", "redis:alpine", "left/db")
	steps.command("Map right cycle router", "map", "caddy:2", "right")
	steps.command("Mount right cycle root", "mount", "alpine:3.22", "right/", "--", "sleep", "infinity")
	steps.command("Mount right cycle component", "mount", "nginx:alpine", "right/a")
	steps.command("Import right cycle service", "import", "redis:alpine", "right/db")
	steps.command("Mount right router under left", "mount", "./right", "left/right-router")
	steps.command("Mount left router under right cycle", "mount", "./left", "right/left-router")
	steps.command("Mount right router path under left", "mount", "./right/", "left/right-router-path")
	steps.command("Mount left router path under right cycle", "mount", "./left/", "right/left-router-path")
	steps.reject("Reject right component under left", "mount", "./right/a", "left/right-component")
	steps.reject("Reject left component under right cycle", "mount", "./left/a", "right/left-component")
	steps.reject("Reject right service under left", "import", "./right/db", "left/right-service")
	steps.reject("Reject left service under right cycle", "import", "./left/db", "right/left-service")
	steps.command("List left cycle domain", "ls", "-r", "left")
	steps.includes("Left cycle domain lists right router link", "left/right-router -> "+filepath.Join(workspace, "right"))
	steps.includes("Left cycle domain normalizes right router path", "left/right-router-path -> "+filepath.Join(workspace, "right"))
	steps.excludes("Left cycle domain excludes right component link", "left/right-component")
	steps.excludes("Left cycle domain excludes right service link", "left/right-service")
	steps.command("List right cycle domain", "ls", "-r", "right")
	steps.includes("Right cycle domain keeps root", "right/\n")
	steps.includes("Right cycle domain keeps component", "right/a")
	steps.includes("Right cycle domain keeps service", "right/db")
	steps.includes("Right cycle domain lists left router link", "right/left-router -> "+filepath.Join(workspace, "left"))
	steps.includes("Right cycle domain normalizes left router path", "right/left-router-path -> "+filepath.Join(workspace, "left"))
	steps.excludes("Right cycle domain excludes left component link", "right/left-component")
	steps.excludes("Right cycle domain excludes left service link", "right/left-service")
	steps.command("Remove left router link from right", "rm", "right/left-router")
	steps.command("Remove left router path from right", "rm", "right/left-router-path")
	steps.command("Remove right router link from left", "rm", "left/right-router")
	steps.command("Remove right router path from left", "rm", "left/right-router-path")
	steps.command("Remove right cycle domain recursively", "rm", "-r", "right")
	steps.command("Remove left cycle domain recursively", "rm", "-r", "left")
}
