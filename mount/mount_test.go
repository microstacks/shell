// Copyright 2026 Infranet Technologies, PBC
// Author: Ashish Thakwani
// SPDX-License-Identifier: BUSL-1.1
// Change Date: Four years after first public distribution of this version under BUSL-1.1.
// Change License: MPL-2.0 (see LICENSE).

package mount

import (
	"strings"
	"testing"

	"github.com/microstacks/stack/block"
	"github.com/urfave/cli"
)

func TestCreateComponent(t *testing.T) {
	mounted := create(block.COMPONENT, block.From("nginx:alpine"), "api")
	spec := mounted.Inspect()

	if spec.Type != block.COMPONENT {
		t.Fatalf("type = %s, want %s", spec.Type, block.COMPONENT)
	}
	if spec.Rank != 1 {
		t.Fatalf("rank = %d, want 1", spec.Rank)
	}
}

func TestCreateService(t *testing.T) {
	imported := create(block.SERVICE, block.From("mysql:8"), "mysql")
	spec := imported.Inspect()

	if spec.Type != block.SERVICE {
		t.Fatalf("type = %s, want %s", spec.Type, block.SERVICE)
	}
	if spec.Rank != 2 {
		t.Fatalf("rank = %d, want 2", spec.Rank)
	}
}

func TestServiceRootOnlyAcceptsServices(t *testing.T) {
	root := block.New(block.From("proxysql:latest"), block.Kind(block.SERVICE), block.Rank(2))
	root = block.Path("/")(root)
	root = block.Hash("root")(root)

	service := block.New(block.From("mysql:latest"), block.Tag("mysql"), block.Kind(block.SERVICE), block.Rank(2))
	if _, err := root.Stack(service); err != nil {
		t.Fatalf("service child failed: %v", err)
	}
	component := block.New(block.From("adminer:latest"), block.Tag("admin"), block.Kind(block.COMPONENT), block.Rank(1))
	if _, err := root.Stack(component); err == nil {
		t.Fatal("component child under service root succeeded")
	}
}

func TestHTTPPort(t *testing.T) {
	port, err := httpPort(3000)
	if err != nil {
		t.Fatal(err)
	}
	if port != 3000 {
		t.Fatalf("port = %d, want 3000", port)
	}
}

func TestHTTPPortRejectsOutOfRange(t *testing.T) {
	for _, port := range []int{-1, 65536} {
		if _, err := httpPort(port); err == nil {
			t.Fatalf("httpPort(%d) succeeded, want error", port)
		}
	}
}

func TestMountArgsConsumesBraceExpandedRequiredEndpoints(t *testing.T) {
	args, required := mountArgs(cli.Args{
		"127.0.0.2:6379",
		"127.0.0.3:6379",
		"redis:latest",
		"local.redis.com/admin",
		"redis-cli",
	}, []string{"127.0.0.1:6379"})

	wantRequired := []string{"127.0.0.1:6379", "127.0.0.2:6379", "127.0.0.3:6379"}
	if len(required) != len(wantRequired) {
		t.Fatalf("required length = %d, want %d: %#v", len(required), len(wantRequired), required)
	}
	for i := range wantRequired {
		if required[i] != wantRequired[i] {
			t.Fatalf("required[%d] = %q, want %q", i, required[i], wantRequired[i])
		}
	}
	if len(args) != 3 || args[0] != "redis:latest" || args[1] != "local.redis.com/admin" || args[2] != "redis-cli" {
		t.Fatalf("args = %#v, want image, address, trailing command", args)
	}
}

func TestImageTargetsPreservesSingleTargetTrailingCommand(t *testing.T) {
	targets, trailing := imageTargetsWith(cli.Args{
		"local.app.com/",
		"sh",
		"-c",
		"sleep 3600",
	}, func(destination string) bool {
		return destination == "local.app.com/"
	})

	if len(targets) != 1 || targets[0] != "local.app.com/" {
		t.Fatalf("targets = %#v, want single local.app.com/", targets)
	}
	wantTrailing := []string{"sh", "-c", "sleep 3600"}
	if len(trailing) != len(wantTrailing) {
		t.Fatalf("trailing length = %d, want %d: %#v", len(trailing), len(wantTrailing), trailing)
	}
	for i := range wantTrailing {
		if trailing[i] != wantTrailing[i] {
			t.Fatalf("trailing[%d] = %q, want %q", i, trailing[i], wantTrailing[i])
		}
	}
}

func TestImageTargetsAcceptsMultipleKnownDestinations(t *testing.T) {
	targets, trailing := imageTargetsWith(cli.Args{
		"local.app.com/a",
		"local.app.com/b",
		"local.app.com/c",
	}, func(destination string) bool {
		return strings.HasPrefix(destination, "local.app.com/")
	})

	want := []string{"local.app.com/a", "local.app.com/b", "local.app.com/c"}
	if len(trailing) != 0 {
		t.Fatalf("trailing = %#v, want none", trailing)
	}
	if len(targets) != len(want) {
		t.Fatalf("targets length = %d, want %d: %#v", len(targets), len(want), targets)
	}
	for i := range want {
		if targets[i] != want[i] {
			t.Fatalf("targets[%d] = %q, want %q", i, targets[i], want[i])
		}
	}
}

func TestNormalizeRequiredSplitsCommaList(t *testing.T) {
	got := normalizeRequired([]string{"127.0.0.1:6379, 127.0.0.2:6379", "127.0.0.3:6379"})
	want := []string{"127.0.0.1:6379", "127.0.0.2:6379", "127.0.0.3:6379"}
	if len(got) != len(want) {
		t.Fatalf("normalizeRequired length = %d, want %d: %#v", len(got), len(want), got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("normalizeRequired[%d] = %q, want %q", i, got[i], want[i])
		}
	}
}

func TestWaitForEnvUsesMicrostacksMetadataName(t *testing.T) {
	if waitForEnv != "com.microstacks.require.endpoint" {
		t.Fatalf("waitForEnv = %q, want com.microstacks.require.endpoint", waitForEnv)
	}
}
