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

	swarmtypes "github.com/docker/docker/api/types/swarm"
	"github.com/microstacks/stack/block"
	"github.com/microstacks/stack/vector"
)

func TestCompareNoChanges(t *testing.T) {
	spec := swarmtypes.ServiceSpec{Annotations: swarmtypes.Annotations{Name: "vector"}}
	source := swarmtypes.Service{Spec: swarmtypes.ServiceSpec{Annotations: swarmtypes.Annotations{Labels: map[string]string{block.BLOCK: "block"}}}}
	current := vector.Instance{Block: "block", Service: swarmtypes.Service{Spec: spec}}
	changes := compare([]vector.Projection{{Address: "map/1", Source: &source, Vector: &current, Spec: &spec}})
	if len(changes) != 0 {
		t.Fatalf("compare returned %d changes, want 0", len(changes))
	}
}

func TestCompareMissingOrphanedAndChanged(t *testing.T) {
	desired := swarmtypes.ServiceSpec{Annotations: swarmtypes.Annotations{Name: "desired"}}
	actual := swarmtypes.ServiceSpec{Annotations: swarmtypes.Annotations{Name: "actual"}}
	source := swarmtypes.Service{Spec: swarmtypes.ServiceSpec{Annotations: swarmtypes.Annotations{Labels: map[string]string{block.BLOCK: "new"}}}}
	current := vector.Instance{Block: "old", Service: swarmtypes.Service{Spec: actual}}
	changes := compare([]vector.Projection{
		{Address: "map/1", Source: &source},
		{Address: "map/2", Vector: &current},
		{Address: "map/3", Source: &source, Vector: &current, Spec: &desired},
	})
	if len(changes) != 3 {
		t.Fatalf("compare returned %d changes, want 3", len(changes))
	}
	if changes[0].Status != "missing" || changes[1].Status != "orphaned" || changes[2].Status != "changed" {
		t.Fatalf("statuses = %q, %q, %q", changes[0].Status, changes[1].Status, changes[2].Status)
	}
	if changes[2].Reason != "revision" {
		t.Fatalf("reason = %q, want revision", changes[2].Reason)
	}
}

func TestCompareSpecChange(t *testing.T) {
	desired := swarmtypes.ServiceSpec{Annotations: swarmtypes.Annotations{Name: "vector", Labels: map[string]string{"version": "2"}}}
	actual := swarmtypes.ServiceSpec{Annotations: swarmtypes.Annotations{Name: "vector", Labels: map[string]string{"version": "1"}}}
	source := swarmtypes.Service{Spec: swarmtypes.ServiceSpec{Annotations: swarmtypes.Annotations{Labels: map[string]string{block.BLOCK: "block"}}}}
	current := vector.Instance{Block: "block", Service: swarmtypes.Service{Spec: actual}}
	changes := compare([]vector.Projection{{Address: "map/1", Source: &source, Vector: &current, Spec: &desired}})
	if len(changes) != 1 || changes[0].Reason != "spec" {
		t.Fatalf("changes = %#v", changes)
	}
	if len(changes[0].Details) != 1 || changes[0].Details[0].Field != "Labels.version" {
		t.Fatalf("details = %#v", changes[0].Details)
	}
}

func TestCompareIgnoresEngineDefaults(t *testing.T) {
	zero := uint64(0)
	desired := swarmtypes.ServiceSpec{
		TaskTemplate: swarmtypes.TaskSpec{
			ContainerSpec: &swarmtypes.ContainerSpec{},
			RestartPolicy: &swarmtypes.RestartPolicy{},
		},
		EndpointSpec: &swarmtypes.EndpointSpec{},
	}
	actual := swarmtypes.ServiceSpec{
		TaskTemplate: swarmtypes.TaskSpec{
			ContainerSpec: &swarmtypes.ContainerSpec{Isolation: "default"},
			RestartPolicy: &swarmtypes.RestartPolicy{MaxAttempts: &zero},
			Runtime:       "container",
		},
		EndpointSpec: &swarmtypes.EndpointSpec{Mode: swarmtypes.ResolutionModeVIP},
	}
	source := swarmtypes.Service{Spec: swarmtypes.ServiceSpec{Annotations: swarmtypes.Annotations{Labels: map[string]string{block.BLOCK: "block"}}}}
	current := vector.Instance{Block: "block", Service: swarmtypes.Service{Spec: actual}}
	changes := compare([]vector.Projection{{Address: "map/1", Source: &source, Vector: &current, Spec: &desired}})
	if len(changes) != 0 {
		t.Fatalf("compare returned engine defaults as changes: %#v", changes)
	}
}

func TestOutput(t *testing.T) {
	printed := capture(t, func() {
		output([]change{{Status: "changed", Address: "map/1", Block: "new", Vector: "old", Reason: "revision"}})
	})
	var payload struct {
		Changes []change `json:"changes"`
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
