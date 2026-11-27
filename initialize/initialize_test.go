// Copyright 2026 Infranet Technologies, PBC
// Author: Ashish Thakwani
// SPDX-License-Identifier: BUSL-1.1
// Change Date: Four years after first public distribution of this version under BUSL-1.1.
// Change License: MPL-2.0 (see LICENSE).

package initialize

import (
	"testing"

	"github.com/microstacks/stack/block"
)

func TestExports(t *testing.T) {
	templates := []block.Template{
		block.Endpoint{Port: 8080, Protocol: "tcp"},
		block.Endpoint{Port: 443, Protocol: "tcp"},
		block.Endpoint{Port: 53, Protocol: "udp"},
		block.Env{Key: "EXAMPLE", Value: "unchanged"},
	}
	gateway := block.New(block.Image{Name: "caddy", Version: "2"}, block.Kind(block.GATEWAY))
	instance, err := block.Spec(append(templates, exports(templates)...)...).Apply(gateway)
	if err != nil {
		t.Fatal(err)
	}
	endpoints := instance.Inspect().Endpoints
	if len(endpoints) != 3 {
		t.Fatalf("expected three exported endpoints, got %#v", endpoints)
	}
	for _, endpoint := range endpoints {
		if endpoint.Block != edge {
			t.Fatalf("%s is not exported to %s", endpoint.String(), edge)
		}
	}
}
