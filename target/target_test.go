// Copyright 2026 Infranet Technologies, PBC
// Author: Ashish Thakwani
// SPDX-License-Identifier: BUSL-1.1
// Change Date: Four years after first public distribution of this version under BUSL-1.1.
// Change License: MPL-2.0 (see LICENSE).

package target

import (
	"errors"
	"testing"

	"github.com/microstacks/stack/block"
)

type registry struct {
	notation string
	err      error
}

func (current *registry) Resolve(notation string) (block.Block, error) {
	current.notation = notation
	return nil, current.err
}

func TestResolve(t *testing.T) {
	registry := &registry{}
	resolved, err := Resolve(registry, "example.com/api")
	if err != nil {
		t.Fatal(err)
	}
	if resolved != nil {
		t.Fatalf("block = %#v, want nil", resolved)
	}
	if registry.notation != "example.com/api" {
		t.Fatalf("notation = %q, want example.com/api", registry.notation)
	}
}

func TestError(t *testing.T) {
	want := errors.New("not found")
	_, err := Resolve(&registry{err: want}, "example.com/1")
	if !errors.Is(err, want) {
		t.Fatalf("error = %v, want %v", err, want)
	}
}
