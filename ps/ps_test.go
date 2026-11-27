// Copyright 2026 Infranet Technologies, PBC
// Author: Ashish Thakwani
// SPDX-License-Identifier: BUSL-1.1
// Change Date: Four years after first public distribution of this version under BUSL-1.1.
// Change License: MPL-2.0 (see LICENSE).

package ps

import (
	"strings"
	"testing"
	"time"

	swarmtypes "github.com/docker/docker/api/types/swarm"
	"github.com/microstacks/stack/block"
	"github.com/microstacks/stack/vector"
)

func TestRenderKeepsVectorAtEnd(t *testing.T) {
	output := render([]row{
		{
			kind:   "ROUTER",
			image:  "caddy:2",
			node:   "Microstacks",
			nodeip: "10.45.0.1",
			status: "running",
			uptime: "2m",
			vector: "com.example.local/abc123",
		},
		{
			kind:   "SERVICE",
			image:  "mongo:8.3.7",
			node:   "Microstacks",
			nodeip: "10.45.0.1",
			status: "running",
			uptime: "10m",
			vector: "com.example.local/query/config/shard0/0123456789ab",
		},
	})

	lines := strings.Split(strings.TrimSpace(output), "\n")
	if len(lines) != 3 {
		t.Fatalf("rendered %d lines, want 3:\n%s", len(lines), output)
	}
	if !strings.HasPrefix(lines[0], "TYPE") || !strings.HasSuffix(lines[0], "VECTOR") {
		t.Fatalf("unexpected header: %q", lines[0])
	}
	if !strings.HasPrefix(lines[1], "ROUTER") || !strings.HasSuffix(lines[1], "com.example.local/abc123") {
		t.Fatalf("unexpected router row: %q", lines[1])
	}
	if !strings.HasPrefix(lines[2], "SERVICE") || !strings.HasSuffix(lines[2], "com.example.local/query/config/shard0/0123456789ab") {
		t.Fatalf("unexpected service row: %q", lines[2])
	}
}

func TestRenderOrdersParentBeforeChildren(t *testing.T) {
	output := render([]row{
		{kind: "COMPONENT", vector: "admin.home.local/10"},
		{kind: "COMPONENT", vector: "admin.home.local/2"},
		{kind: "ROUTER", vector: "admin.home.local"},
	})
	lines := strings.Split(strings.TrimSpace(output), "\n")
	if !strings.HasSuffix(lines[1], "admin.home.local") {
		t.Fatalf("router is not first:\n%s", output)
	}
	if !strings.HasSuffix(lines[2], "admin.home.local/2") || !strings.HasSuffix(lines[3], "admin.home.local/10") {
		t.Fatalf("children are not in numeric order:\n%s", output)
	}
}

func TestRenderDeduplicatesVectorsFromRuntimeAliases(t *testing.T) {
	rows := []row{
		{kind: "ROUTER", vector: "admin.home.local"},
		{kind: "ROUTER", vector: "admin.home.local"},
		{kind: "SERVICE", vector: "admin.home.local/mysql"},
		{kind: "SERVICE", vector: "admin.home.local/mysql"},
	}
	lines := strings.Split(strings.TrimSpace(render(rows)), "\n")
	if len(lines) != 3 {
		t.Fatalf("rendered %d lines, want header and two vectors:\n%s", len(lines), render(rows))
	}
}

func TestDependencyPathsDoNotNameAnInstance(t *testing.T) {
	link := swarmtypes.Service{Spec: swarmtypes.ServiceSpec{Annotations: swarmtypes.Annotations{
		Labels: map[string]string{block.LINK: "mysql"},
	}}}
	instances := []vector.Instance{
		{Map: "admin.local", Type: block.GATEWAY, Block: "router", Path: "/admin.local", Index: 1},
		{Map: "admin.local", Type: block.COMPONENT, Block: "root", Path: "/", Index: 1},
		{Map: "admin.local", Type: block.SERVICE, Block: "mysql", Path: "/mysql", Index: 2},
		{Map: "admin.local", Type: block.SERVICE, Block: "link", Path: "/peer", Service: link},
	}
	paths := destinations(instances)
	if len(paths) != 3 || paths["router"] != "admin.local" || paths["root"] != "admin.local/" || paths["mysql"] != "admin.local/mysql" {
		t.Fatalf("unexpected dependency targets: %v", paths)
	}
	output := render([]row{{kind: "SERVICE", vector: path(instances[3]), target: paths["mysql"], status: "linked"}})
	if !strings.HasSuffix(output, "admin.local/peer -> admin.local/mysql\n") {
		t.Fatalf("unexpected dependency row:\n%s", output)
	}
}

func TestVisibleRequiresRecursiveForMapChildren(t *testing.T) {
	if visible("1.admin", "1.admin", "1.admin/mysql", false) {
		t.Fatal("map child visible without recursion")
	}
	if !visible("1.admin", "1.admin", "1.admin", false) {
		t.Fatal("map router hidden without recursion")
	}
	if !visible("1.admin", "1.admin", "1.admin/mysql", true) {
		t.Fatal("map child hidden with recursion")
	}
	if !visible("1.admin/mysql", "1.admin", "1.admin/mysql", false) {
		t.Fatal("exact dependency hidden without recursion")
	}
	if visible("", "1.admin", "1.admin/mysql", false) {
		t.Fatal("global child visible without recursion")
	}
}

func TestFormatUptime(t *testing.T) {
	now := time.Date(2026, 8, 13, 12, 0, 0, 0, time.UTC)
	cases := map[string]time.Time{
		"5s": now.Add(-5 * time.Second),
		"3m": now.Add(-3 * time.Minute),
		"2h": now.Add(-2 * time.Hour),
		"4d": now.Add(-4 * 24 * time.Hour),
		"0s": now.Add(time.Second),
		"":   {},
	}
	for want, created := range cases {
		if got := formatUptime(created, now); got != want {
			t.Fatalf("formatUptime() = %q, want %q", got, want)
		}
	}
}

func TestActiveIgnoresHistoricalFailure(t *testing.T) {
	historical := swarmtypes.Task{
		DesiredState: swarmtypes.TaskStateShutdown,
		Status:       swarmtypes.TaskStatus{State: swarmtypes.TaskStateFailed},
	}
	if active(historical) {
		t.Fatal("historical failed task is active")
	}

	running := swarmtypes.Task{
		DesiredState: swarmtypes.TaskStateRunning,
		Status:       swarmtypes.TaskStatus{State: swarmtypes.TaskStateRunning},
	}
	if !active(running) {
		t.Fatal("running task is not active")
	}
}
