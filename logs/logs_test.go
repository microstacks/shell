// Copyright 2026 Infranet Technologies, PBC
// Author: Ashish Thakwani
// SPDX-License-Identifier: BUSL-1.1
// Change Date: Four years after first public distribution of this version under BUSL-1.1.
// Change License: MPL-2.0 (see LICENSE).

package logs

import (
	"bytes"
	"context"
	"io"
	"sync"
	"testing"

	"github.com/docker/docker/api/types/container"
	swarmtypes "github.com/docker/docker/api/types/swarm"
	"github.com/microstacks/stack/block"
	"github.com/microstacks/stack/vector"
)

func TestSelectVectorMap(t *testing.T) {
	vectors := fixtures()
	selected := choose(vectors, "site.example", "site.example", "", 1, false)
	assert(t, selected, "/", 1)
}

func TestSelectVectorMapRecursively(t *testing.T) {
	selected := choose(fixtures(), "site.example", "site.example", "", 1, true)
	if len(selected) != 5 {
		t.Fatalf("selected %d vectors, want 5", len(selected))
	}
}

func TestSelectVectorPath(t *testing.T) {
	selected := choose(fixtures(), "site.example", "site.example/api", "/api", 0, false)
	if len(selected) != 2 {
		t.Fatalf("selected %d vectors, want 2", len(selected))
	}
	assert(t, selected[:1], "/api", 1)
	assert(t, selected[1:], "/api", 2)
}

func TestSelectRootPathExcludesRouter(t *testing.T) {
	selected := choose(fixtures(), "site.example", "site.example/", "/", 0, false)
	assert(t, selected, "/", 1)
	if selected[0].Type != block.COMPONENT {
		t.Fatalf("selected type %q, want %q", selected[0].Type, block.COMPONENT)
	}
}

func TestSelectVectorPathRecursively(t *testing.T) {
	selected := choose(fixtures(), "site.example", "site.example/api", "/api", 0, true)
	if len(selected) != 3 {
		t.Fatalf("selected %d vectors, want 3", len(selected))
	}
}

func TestSelectVector(t *testing.T) {
	selected := choose(fixtures(), "site.example", "site.example/api/2", "/api", 2, false)
	assert(t, selected, "/api", 2)
}

func TestReadUsesVectorService(t *testing.T) {
	var service string
	var options container.LogsOptions
	var output sync.Mutex
	current := request{
		ctx: context.Background(),
		logs: func(_ context.Context, id string, current container.LogsOptions) (io.ReadCloser, error) {
			service = id
			options = current
			return io.NopCloser(bytes.NewReader(nil)), nil
		},
		timestamps: true,
		tail:       25,
		output:     &output,
	}
	if err := current.read(fixtures()[2]); err != nil {
		t.Fatal(err)
	}
	if service != "api-1" {
		t.Fatalf("service = %q, want api-1", service)
	}
	if !options.ShowStdout || !options.ShowStderr || !options.Timestamps || options.Follow || options.Tail != "25" {
		t.Fatalf("options = %#v", options)
	}
}

func fixtures() []vector.Instance {
	return []vector.Instance{
		{Service: swarmtypes.Service{ID: "router"}, Map: "site.example", Path: "/", Type: block.ROUTER, Index: 1},
		{Service: swarmtypes.Service{ID: "root"}, Map: "site.example", Path: "/", Type: block.COMPONENT, Index: 1},
		{Service: swarmtypes.Service{ID: "api-1"}, Map: "site.example", Path: "/api", Type: block.SERVICE, Index: 1},
		{Service: swarmtypes.Service{ID: "api-2"}, Map: "site.example", Path: "/api", Type: block.SERVICE, Index: 2},
		{Service: swarmtypes.Service{ID: "worker"}, Map: "site.example", Path: "/api/worker", Type: block.SERVICE, Index: 1},
	}
}

func assert(t *testing.T, vectors []vector.Instance, path string, index int) {
	t.Helper()
	if len(vectors) != 1 || vectors[0].Path != path || vectors[0].Index != index {
		t.Fatalf("vectors = %#v, want path %q index %d", vectors, path, index)
	}
}
