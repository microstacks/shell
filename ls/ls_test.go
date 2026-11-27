// Copyright 2026 Infranet Technologies, PBC
// Author: Ashish Thakwani
// SPDX-License-Identifier: BUSL-1.1
// Change Date: Four years after first public distribution of this version under BUSL-1.1.
// Change License: MPL-2.0 (see LICENSE).

package ls

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/microstacks/shell/source"
	"github.com/microstacks/stack/block"
)

func TestTruncate(t *testing.T) {
	if got := truncate("abc"); got != "abc" {
		t.Fatalf("short = %s, want abc", got)
	}
	if got := truncate("123456789012345"); got != "123456789012" {
		t.Fatalf("long = %s, want first 12 chars", got)
	}
}

func TestReferenceShowsFullFilesystemPath(t *testing.T) {
	root := t.TempDir()
	provider := block.New(block.From("redis:alpine"), block.Kind(block.GATEWAY), block.Hash("provider"))
	dependency := block.New(block.From("redis:alpine"), block.Kind(block.SERVICE), block.Hash("dependency"))
	dependency, err := (block.Reference{Block: provider}).Apply(dependency)
	if err != nil {
		t.Fatal(err)
	}
	dependency, err = (block.Label{Key: source.Label, Value: "../redis"}).Apply(dependency)
	if err != nil {
		t.Fatal(err)
	}

	got := reference(dependency, filepath.Join(root, "application"))
	want := filepath.Join(root, "redis")
	if got != want {
		t.Fatalf("reference = %q, want %q", got, want)
	}
}

func TestRenderShowsFilesystemColumnsAndLink(t *testing.T) {
	output := render([]row{{
		kind:    "SERVICE",
		image:   "redis:latest",
		hash:    "123456789012",
		address: "application/redis",
		target:  "redis",
	}})

	for _, header := range []string{"TYPE", "IMAGE", "HASH", "BLOCK"} {
		if !strings.Contains(output, header) {
			t.Fatalf("output missing %s header:\n%s", header, output)
		}
	}
	for _, runtime := range []string{"NODE", "NODEIP", "VECTORS", "UPDATED", "STATUS", "UPTIME"} {
		if strings.Contains(output, runtime) {
			t.Fatalf("output contains runtime column %s:\n%s", runtime, output)
		}
	}
	if !strings.Contains(output, "application/redis -> redis") {
		t.Fatalf("output missing link notation:\n%s", output)
	}
}

func TestBlockTypeUsesRouterForGateway(t *testing.T) {
	if got := blockType(block.GATEWAY); got != "ROUTER" {
		t.Fatalf("blockType(gateway) = %q, want ROUTER", got)
	}
	if got := blockType(block.COMPONENT); got != "COMPONENT" {
		t.Fatalf("blockType(component) = %q, want COMPONENT", got)
	}
	if got := blockType(block.SERVICE); got != "SERVICE" {
		t.Fatalf("blockType(service) = %q, want SERVICE", got)
	}
}
