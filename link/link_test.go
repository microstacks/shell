// Copyright 2026 Infranet Technologies, PBC
// Author: Ashish Thakwani
// SPDX-License-Identifier: BUSL-1.1
// Change Date: Four years after first public distribution of this version under BUSL-1.1.
// Change License: MPL-2.0 (see LICENSE).

package link

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/microstacks/stack/block"
	"github.com/microstacks/stack/source"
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

func TestRelativeSourceStaysInStack(t *testing.T) {
	workspace := t.TempDir()
	root := filepath.Join(workspace, "application")
	for _, path := range []string{filepath.Join(root, "redis"), filepath.Join(workspace, "outside")} {
		if err := os.MkdirAll(path, 0755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(root, ".stack"), nil, 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("../outside", filepath.Join(root, "escape")); err != nil {
		t.Fatal(err)
	}
	t.Chdir(workspace)
	for _, test := range []struct {
		ref, want string
		valid     bool
	}{
		{"./application/redis", "/redis", true},
		{"./application/.stack", "", true},
		{"./application", "/", true},
		{"./outside", "", false},
		{"./application/escape", "", false},
		{filepath.Join(root, "redis"), "", false},
	} {
		input := source.Source{Type: source.Local, Value: test.ref}
		got, err := relativeSource(input, root)
		if (err == nil) != test.valid || got != test.want {
			t.Errorf("%s: (%q, %v), want (%q, valid=%t)", test.ref, got, err, test.want, test.valid)
		}
	}
}
