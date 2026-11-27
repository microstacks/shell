// Copyright 2026 Infranet Technologies, PBC
// Author: Ashish Thakwani
// SPDX-License-Identifier: BUSL-1.1
// Change Date: Four years after first public distribution of this version under BUSL-1.1.
// Change License: MPL-2.0 (see LICENSE).

package e2e

import (
	"regexp"
	"strings"
	"testing"
	"time"
)

type checks struct {
	t      *testing.T
	run    runner
	output string
}

func (current *checks) step(name string, check func(*testing.T)) {
	current.t.Helper()
	if !current.t.Run(name, check) {
		current.t.FailNow()
	}
}

func (current *checks) command(name string, arguments ...string) {
	current.step(name, func(t *testing.T) {
		current.output = current.run.expect(t, 5*time.Minute, arguments...)
	})
}

func (current *checks) reject(name string, arguments ...string) {
	current.step(name, func(t *testing.T) {
		current.output = current.run.reject(t, time.Minute, arguments...)
	})
}

func (current *checks) includes(name string, expected string) {
	current.step(name, func(t *testing.T) { contains(t, current.output, expected) })
}

func (current *checks) excludes(name string, forbidden string) {
	current.step(name, func(t *testing.T) {
		if strings.Contains(current.output, forbidden) {
			t.Fatalf("unexpected %q in:\n%s", forbidden, current.output)
		}
	})
}

func (current *checks) matches(name string, pattern string) {
	current.step(name, func(t *testing.T) {
		if !regexp.MustCompile(pattern).MatchString(current.output) {
			t.Fatalf("no match for %q in:\n%s", pattern, current.output)
		}
	})
}

func (current *checks) running(name string, target string, count int) {
	current.step(name, func(t *testing.T) {
		current.output = waitRunning(t, current.run, target, count)
	})
}

func vectorLifecycle(t *testing.T, binary string, environment []string) {
	t.Helper()
	current := example(t, binary, environment, "lifecycle")
	defer current.cleanup()
	stack, domain := current.control, current.domain
	steps := checks{t: t, run: current.run}

	steps.command("Map lifecycle block stack", "map", "caddy:2", stack, "--", "caddy", "reverse-proxy", "--from", ":80", "--to", "127.0.0.1:80")
	steps.command("Mount lifecycle root block", "mount", "--http-port", "80", "nginx:alpine", stack+"/")
	steps.command("Import lifecycle service", "import", "redis:alpine", stack+"/redis")
	steps.reject("Reject scale before vector map exists", "scale", domain+"/")
	steps.command("Deploy vector map to local node", "deploy", stack, domain)
	steps.command("List automatically snapped vector map", "ps", "-r", domain)
	steps.matches("Deploy snaps vectors by default", `(?m)^COMPONENT\s+.*\brunning\b.*?/1$`)
	steps.command("Remove automatically snapped vector map without explicit runtime", "kill", "-r", domain)

	steps.command("Deploy staged vector map", "deploy", "--stage", stack, domain)
	steps.includes("Deploy reports Vector Map domain", "Domain mapped: "+domain)
	steps.includes("Deploy reports default runtime", "Vector map runtime: docker://"+domain)
	steps.command("List staged vector map", "ps", "-r", domain)
	steps.includes("Router vector has stable map identity", " "+domain+"\n")
	steps.excludes("Vector listing does not include runtime prefixes", "docker://")
	steps.command("List staged vector map using Docker prefix", "ps", "docker://"+domain)
	steps.includes("Prefixed input still returns the bare vector name", " "+domain+"\n")
	steps.command("Inspect runtime", "info")
	steps.includes("Runtime is Docker", "Runtime: docker")
	steps.includes("Swarm manager is healthy", "Health: healthy")
	steps.command("List all staged vectors again", "ps", "-r", domain)
	steps.includes("Root vector has stable index one", domain+"/1")
	steps.matches("Vectors begin staged", `(?m)^COMPONENT\s+.*\bstaged\b.*?/1$`)
	steps.reject("Reject runtime-prefixed snap node", "snap", domain, "tcp://edge-1:1983")
	steps.command("Snap complete vector map", "snap", "-r", domain)
	steps.running("Wait for snapped root vector", domain+"/1", 1)
	steps.running("Wait for snapped router vector", domain, 3)
	steps.command("List running vector map", "ps", "-r", domain)
	steps.matches("Snapped vectors are running", `(?m)^ROUTER\s+.*\brunning\b`)
	steps.command("Compare current vector map with block stack", "diff", domain)
	steps.includes("Unmodified vector map has no drift", "No differences")
	steps.command("Read router vector-map logs", "logs", domain)
	steps.command("Read root vector-path logs", "logs", domain+"/")
	steps.command("Read exact root vector logs", "logs", domain+"/1")
	steps.command("Read vector-map logs recursively", "logs", "-r", domain)
	steps.reject("Reject block stack as logs target", "logs", stack)

	steps.reject("Reject recursive scale option", "scale", "-r", domain+"/")
	steps.reject("Reject multiple vector paths", "scale", domain+"/", domain+"/")
	steps.command("Scale root vector path", "scale", domain+"/")
	steps.command("List scaled vector map", "ps", "-r", domain)
	steps.includes("Scale creates stable index two", domain+"/2")
	steps.matches("New vector remains staged", `(?m)^COMPONENT\s+.*\bstaged\b.*?/2$`)
	steps.command("Snap second root instance", "snap", domain+"/2")
	steps.command("Update canonical root block", "update", "--env-add", "LIFECYCLE_VERSION=2", stack+"/")
	steps.command("Upgrade only vector two", "upgrade", domain+"/2")
	steps.command("Inspect upgraded vector identity", "ps", domain+"/2")
	steps.includes("Upgraded vector has stable identity", domain+"/2")
	steps.command("Inspect older vector identity", "ps", domain+"/1")
	steps.includes("Older vector has stable identity", domain+"/1")
	steps.reject("Detect vector drift from current block stack", "diff", domain)
	steps.matches("Diff identifies changed vector", `(?m)^changed\s+`+regexp.QuoteMeta(domain+"/1")+`\s`)
	steps.excludes("Individual upgrade leaves no drift for vector two", domain+"/2")
	steps.command("Upgrade root vector path", "upgrade", domain+"/")
	steps.command("Confirm upgraded vector map matches block stack", "diff", domain)
	steps.includes("Upgraded vector map reports no drift", "No differences")
	steps.running("Wait for scaled vector", domain+"/2", 1)
	steps.running("Wait for upgraded first vector", domain+"/1", 1)
	steps.command("List passive Block Stack after scaling", "ls", "-r", stack)
	steps.includes("Block Stack still contains root block", stack+"/")
	steps.excludes("Block Stack does not expose vector state", "VECTORS")
	steps.command("List scaled vectors from Vector Map", "ps", "-r", domain)
	steps.includes("Vector Map contains first root vector", domain+"/1")
	steps.includes("Vector Map contains second root vector", domain+"/2")
	steps.command("Scale lifecycle service", "scale", domain+"/redis")
	steps.command("Snap scaled service under its path", "snap", "-r", domain+"/redis")
	steps.running("Wait for both service vectors", domain+"/redis", 2)
	steps.command("Read service instance logs", "logs", "--tail", "5", domain+"/redis/1")
	steps.command("Remove vector map", "kill", "-r", domain)
	steps.reject("Removed vector map is not listed", "ps", domain)
	steps.command("Remove lifecycle block stack", "rm", "-r", stack)
}
