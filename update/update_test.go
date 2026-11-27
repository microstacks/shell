// Copyright 2026 Infranet Technologies, PBC
// Author: Ashish Thakwani
// SPDX-License-Identifier: BUSL-1.1
// Change Date: Four years after first public distribution of this version under BUSL-1.1.
// Change License: MPL-2.0 (see LICENSE).

package update

import "testing"

func TestKeyValuePreservesEqualsInValue(t *testing.T) {
	key, value := keyValue("GODEBUG=tlsmlkem=0")
	if key != "GODEBUG" {
		t.Fatalf("key = %q, want GODEBUG", key)
	}
	if value != "tlsmlkem=0" {
		t.Fatalf("value = %q, want tlsmlkem=0", value)
	}
}
