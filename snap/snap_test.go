// Copyright 2026 Infranet Technologies, PBC
// Author: Ashish Thakwani
// SPDX-License-Identifier: BUSL-1.1
// Change Date: Four years after first public distribution of this version under BUSL-1.1.
// Change License: MPL-2.0 (see LICENSE).

package snap

import "testing"

func TestCommandAcceptsNode(t *testing.T) {
	if Cmd.ArgsUsage != "VECTOR [NODE]" {
		t.Fatalf("ArgsUsage = %q", Cmd.ArgsUsage)
	}
	for _, flag := range Cmd.Flags {
		if flag.GetName() == "node" || flag.GetName() == "interface" {
			t.Fatalf("snap exposes redundant %s flag", flag.GetName())
		}
	}
}

func TestSelector(t *testing.T) {
	tests := map[string]string{
		"":               "",
		" worker-1 ":     "worker-1",
		"10.45.0.2":      "10.45.0.2",
		"[2001:db8::10]": "2001:db8::10",
	}
	for input, expected := range tests {
		actual, err := selector(input)
		if err != nil {
			t.Fatalf("selector(%q): %v", input, err)
		}
		if actual != expected {
			t.Fatalf("selector(%q) = %q, want %q", input, actual, expected)
		}
	}
}

func TestSelectorRejectsEndpoint(t *testing.T) {
	for _, input := range []string{"tcp://worker:2375", "worker:2375", "worker/path", "user@worker"} {
		if _, err := selector(input); err == nil {
			t.Fatalf("selector(%q) succeeded", input)
		}
	}
}
