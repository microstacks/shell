// Copyright 2026 Infranet Technologies, PBC
// Author: Ashish Thakwani
// SPDX-License-Identifier: BUSL-1.1
// Change Date: Four years after first public distribution of this version under BUSL-1.1.
// Change License: MPL-2.0 (see LICENSE).

package diff

import (
	"bytes"
	"encoding/json"
	"io"
	"os"
	"testing"

	"github.com/microstacks/stack/scheduler"
)

func TestOutput(t *testing.T) {
	printed := capture(t, func() {
		output([]scheduler.Change{{Status: "changed", Address: "map/1", Block: "new", Vector: "old", Reason: "revision"}})
	})
	var payload struct {
		Changes []scheduler.Change `json:"changes"`
	}
	if err := json.Unmarshal([]byte(printed), &payload); err != nil {
		t.Fatal(err)
	}
	if len(payload.Changes) != 1 || payload.Changes[0].Address != "map/1" {
		t.Fatalf("output = %s", printed)
	}
}

func capture(t *testing.T, function func()) string {
	t.Helper()
	read, write, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	original := os.Stdout
	os.Stdout = write
	defer func() { os.Stdout = original }()
	function()
	if err := write.Close(); err != nil {
		t.Fatal(err)
	}
	var buffer bytes.Buffer
	if _, err := io.Copy(&buffer, read); err != nil {
		t.Fatal(err)
	}
	if err := read.Close(); err != nil {
		t.Fatal(err)
	}
	return buffer.String()
}
