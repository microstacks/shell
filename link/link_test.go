// Copyright 2026 Infranet Technologies, PBC
// Author: Ashish Thakwani
// SPDX-License-Identifier: BUSL-1.1
// Change Date: Four years after first public distribution of this version under BUSL-1.1.
// Change License: MPL-2.0 (see LICENSE).

package link

import (
	"testing"

	"github.com/microstacks/stack/block"
)

func TestContractCopiesDependencyEndpoints(t *testing.T) {
	target := block.New(block.From("redis:alpine"), block.Kind(block.SERVICE))
	target = contract(target, []block.Endpoint{{Port: 6379, Protocol: "tcp"}})

	endpoints := target.Inspect().Endpoints
	if len(endpoints) != 1 {
		t.Fatalf("endpoints = %#v, want one", endpoints)
	}
	if endpoints[0].Port != 6379 || endpoints[0].Protocol != "tcp" {
		t.Fatalf("endpoint = %#v, want tcp/6379", endpoints[0])
	}
}

func TestContractDoesNotCopyProviderExports(t *testing.T) {
	provider := block.New(block.From("redis:alpine"), block.Hash("provider"))
	endpoint, err := (block.Endpoint{Port: 6379, Protocol: "tcp", Block: "provider-parent"}).Apply(provider)
	if err != nil {
		t.Fatal(err)
	}
	target := contract(block.New(block.From("redis:alpine")), endpoint.Inspect().Endpoints)

	if exports := target.Inspect().Endpoints[0].Exports(); len(exports) != 0 {
		t.Fatalf("exports = %#v, want an unbound interface contract", exports)
	}
}

func TestSourceLocation(t *testing.T) {
	domain, location, err := sourceLocation("wordpress", "wordpress/mysql")
	if err != nil {
		t.Fatal(err)
	}
	if domain != "wordpress" {
		t.Fatalf("domain = %q, want wordpress", domain)
	}
	if location != "" {
		t.Fatalf("location = %q, want empty", location)
	}
}

func TestSourceLocationAllowsBlockWithinStack(t *testing.T) {
	domain, location, err := sourceLocation("redis.com/redis", "redis.com/config/redis")
	if err != nil {
		t.Fatal(err)
	}
	if domain != "redis.com" || location != "/redis" {
		t.Fatalf("sourceLocation = %q, %q", domain, location)
	}
}

func TestSourceLocationRejectsNestedDependency(t *testing.T) {
	for _, source := range []string{"mysql.com/", "mysql.com/mysql", "/mysql", "mysql"} {
		if _, _, err := sourceLocation(source, "wordpress.com/mysql"); err == nil {
			t.Fatalf("sourceLocation(%q) succeeded", source)
		}
	}
}
