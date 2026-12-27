// Copyright 2026 Infranet Technologies, PBC
// SPDX-License-Identifier: BUSL-1.1

package main

import (
	"slices"
	"testing"
)

func TestWSLArgsPreserveStackArguments(t *testing.T) {
	args := []string{"deploy", "./a stack", "0.0.0.0", "--", `literal "quotes" & $HOME`, ""}
	want := append([]string{"--distribution", "Ubuntu 24.04", "--user", "root", "--exec", "/usr/local/bin/stack"}, args...)
	if got := wslArgs("Ubuntu 24.04", args); !slices.Equal(got, want) {
		t.Fatalf("want %q, got %q", want, got)
	}
}
