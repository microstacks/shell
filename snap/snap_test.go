// Copyright 2026 Infranet, PBC
// Author: Ashish Thakwani
// SPDX-License-Identifier: BUSL-1.1
// Change Date: Four years after first public distribution of this version under BUSL-1.1.
// Change License: MPL-2.0 (see LICENSE).

package snap

import "testing"

func TestCommandIsSingleNode(t *testing.T) {
	if Cmd.ArgsUsage != "VECTOR" {
		t.Fatalf("ArgsUsage = %q", Cmd.ArgsUsage)
	}
	for _, flag := range Cmd.Flags {
		if flag.GetName() == "node" || flag.GetName() == "interface" {
			t.Fatalf("single-node snap exposes %s", flag.GetName())
		}
	}
}
