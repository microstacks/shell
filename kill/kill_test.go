// Copyright 2026 Infranet Technologies, PBC
// Author: Ashish Thakwani
// SPDX-License-Identifier: BUSL-1.1
// Change Date: Four years after first public distribution of this version under BUSL-1.1.
// Change License: MPL-2.0 (see LICENSE).

package kill

import (
	"testing"

	swarmtypes "github.com/docker/docker/api/types/swarm"
	"github.com/microstacks/stack/block"
	"github.com/microstacks/stack/vector"
)

func TestVector(t *testing.T) {
	vectors := fixtures()
	selected, err := (selection{address: "site.example/api/2", mapping: vector.Map{Name: "site.example"}, path: "/api", index: 2}).vectors(vectors)
	if err != nil {
		t.Fatal(err)
	}
	if len(selected) != 1 || selected[0].Service.ID != "api-2" {
		t.Fatalf("vectors = %#v, want api-2", selected)
	}
}

func TestRouter(t *testing.T) {
	selected, err := (selection{address: "site.example", mapping: vector.Map{Name: "site.example"}, index: 1}).vectors(fixtures())
	if err != nil {
		t.Fatal(err)
	}
	if len(selected) != 1 || selected[0].Service.ID != "router" {
		t.Fatalf("vectors = %#v, want router", selected)
	}
}

func TestPath(t *testing.T) {
	_, err := (selection{address: "site.example/api", mapping: vector.Map{Name: "site.example"}, path: "/api"}).vectors(fixtures())
	if err == nil {
		t.Fatal("vector path was accepted")
	}
}

func TestRecursivePath(t *testing.T) {
	selected, err := (selection{address: "site.example/api", mapping: vector.Map{Name: "site.example"}, path: "/api", recurse: true}).vectors(fixtures())
	if err != nil {
		t.Fatal(err)
	}
	if len(selected) != 3 {
		t.Fatalf("selected %d vectors, want 3", len(selected))
	}
}

func TestRecursiveMap(t *testing.T) {
	selected, err := (selection{address: "site.example", mapping: vector.Map{Name: "site.example"}, recurse: true}).vectors(fixtures())
	if err != nil {
		t.Fatal(err)
	}
	if len(selected) != 5 {
		t.Fatalf("selected %d vectors, want 5", len(selected))
	}
}

func fixtures() []vector.Instance {
	return []vector.Instance{
		{Service: swarmtypes.Service{ID: "router"}, Map: "site.example", Type: block.ROUTER, Index: 1},
		{Service: swarmtypes.Service{ID: "root"}, Map: "site.example", Path: "/", Type: block.COMPONENT, Index: 1},
		{Service: swarmtypes.Service{ID: "api-1"}, Map: "site.example", Path: "/api", Type: block.SERVICE, Index: 1},
		{Service: swarmtypes.Service{ID: "api-2"}, Map: "site.example", Path: "/api", Type: block.SERVICE, Index: 2},
		{Service: swarmtypes.Service{ID: "worker"}, Map: "site.example", Path: "/api/worker", Type: block.SERVICE, Index: 1},
	}
}
