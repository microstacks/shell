// Copyright 2026 Infranet Technologies, PBC
// Author: Ashish Thakwani
// SPDX-License-Identifier: BUSL-1.1
// Change Date: Four years after first public distribution of this version under BUSL-1.1.
// Change License: MPL-2.0 (see LICENSE).

package ls

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/microstacks/shell/source"
	"github.com/microstacks/stack/block"
	"github.com/urfave/cli"
)

func TestListStackCheckoutInsideAnotherStack(t *testing.T) {
	parent := filepath.Join(t.TempDir(), "immich")
	child := filepath.Join(parent, "openclaw")
	if err := os.MkdirAll(child, 0755); err != nil {
		t.Fatal(err)
	}
	for path, manifest := range map[string]string{
		filepath.Join(parent, ".stack"): `{"version":1,"type":"gateway","image":{"name":"traefik"}}`,
		filepath.Join(parent, ".block"): `{"version":1,"type":"component","image":{"name":"immich"}}`,
		filepath.Join(child, ".stack"):  `{"version":1,"type":"gateway","image":{"name":"caddy"}}`,
		filepath.Join(child, ".block"):  `{"version":1,"type":"component","image":{"name":"openclaw"}}`,
	} {
		if err := os.WriteFile(path, []byte(manifest), 0600); err != nil {
			t.Fatal(err)
		}
	}

	for _, tc := range []struct{ name, dir, target, kind, image string }{
		{"child from parent", parent, "openclaw", "ROUTER", "caddy:latest"},
		{"explicit relative directory", parent, "./openclaw/", "ROUTER", "caddy:latest"},
		{"absolute directory", parent, child, "ROUTER", "caddy:latest"},
		{"inside child", child, ".", "ROUTER", "caddy:latest"},
		{"stack root address", filepath.Dir(parent), "immich/", "COMPONENT", "immich:latest"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Chdir(tc.dir)
			var output bytes.Buffer
			app := cli.NewApp()
			app.Writer = &output
			app.Commands = []cli.Command{Cmd}
			if err := app.Run([]string{"stack", "ls", tc.target}); err != nil {
				t.Fatal(err)
			}
			lines := strings.Split(strings.TrimSpace(output.String()), "\n")
			if len(lines) != 2 {
				t.Fatalf("expected header and one block, got %q", output.String())
			}
			fields := strings.Fields(lines[1])
			if len(fields) < 2 || fields[0] != tc.kind || fields[1] != tc.image {
				t.Fatalf("expected %s %s, got %q", tc.kind, tc.image, lines[1])
			}
		})
	}
}

func TestListRecursiveCheckoutPaths(t *testing.T) {
	parent := filepath.Join(t.TempDir(), "directory with spaces")
	checkout := filepath.Join(parent, "renamed")
	for _, dir := range []string{filepath.Join(checkout, "redis"), filepath.Join(parent, "sibling")} {
		if err := os.MkdirAll(dir, 0755); err != nil {
			t.Fatal(err)
		}
	}
	for path, manifest := range map[string]string{
		filepath.Join(parent, ".stack"):            `{"version":1,"type":"gateway","image":{"name":"traefik"}}`,
		filepath.Join(checkout, ".stack"):          `{"version":1,"type":"gateway","image":{"name":"caddy"}}`,
		filepath.Join(checkout, ".block"):          `{"version":1,"type":"component","image":{"name":"nginx"}}`,
		filepath.Join(checkout, "redis", ".block"): `{"version":1,"type":"service","image":{"name":"redis"}}`,
	} {
		if err := os.WriteFile(path, []byte(manifest), 0600); err != nil {
			t.Fatal(err)
		}
	}
	for _, tc := range []struct{ name, dir, target string }{
		{"absolute with spaces and trailing slash", parent, checkout + string(filepath.Separator)},
		{"relative parent segment", filepath.Join(parent, "sibling"), "../renamed/"},
		{"relative checkout from containing stack", parent, "./renamed/"},
		{"nested relative checkout with trailing slash", filepath.Dir(parent), "directory with spaces/renamed/"},
		{"current checkout", checkout, "./"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Chdir(tc.dir)
			var output bytes.Buffer
			app := cli.NewApp()
			app.Writer, app.Commands = &output, []cli.Command{Cmd}
			if err := app.Run([]string{"stack", "ls", "-r", tc.target}); err != nil {
				t.Fatal(err)
			}
			lines := strings.Split(strings.TrimSpace(output.String()), "\n")
			want := []string{"caddy:latest", "nginx:latest", "redis:latest"}
			if len(lines) != len(want)+1 {
				t.Fatalf("expected header and checkout blocks, got:\n%s", output.String())
			}
			for i, image := range want {
				fields := strings.Fields(lines[i+1])
				if len(fields) < 2 || fields[1] != image {
					t.Fatalf("expected %s, got %q", image, lines[i+1])
				}
			}
		})
	}
}

func TestTruncate(t *testing.T) {
	if got := truncate("abc"); got != "abc" {
		t.Fatalf("short = %s, want abc", got)
	}
	if got := truncate("123456789012345"); got != "123456789012" {
		t.Fatalf("long = %s, want first 12 chars", got)
	}
}

func TestReferenceShowsRelativePath(t *testing.T) {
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

	got := reference(dependency)
	want := "../redis"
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
