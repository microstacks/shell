// Copyright 2026 Infranet Technologies, PBC
// Author: Ashish Thakwani
// SPDX-License-Identifier: BUSL-1.1
// Change Date: Four years after first public distribution of this version under BUSL-1.1.
// Change License: MPL-2.0 (see LICENSE).

package source

import (
	"path/filepath"
	"testing"
)

func TestParse(t *testing.T) {
	tests := []struct {
		input string
		kind  string
		value string
	}{
		{input: "mysql", kind: Auto, value: "mysql"},
		{input: "image://mysql:9.7.1", kind: Image, value: "mysql:9.7.1"},
		{input: "image://registry.example.com:5000/team/mysql:9.7.1", kind: Image, value: "registry.example.com:5000/team/mysql:9.7.1"},
		{input: "image://mysql@sha256:1234", kind: Image, value: "mysql@sha256:1234"},
		{input: "./mysql", kind: Local, value: "./mysql"},
		{input: "../mysql", kind: Local, value: "../mysql"},
		{input: "/srv/stacks/mysql", kind: Local, value: "/srv/stacks/mysql"},
		{input: "file:///srv/stacks/mysql", kind: Local, value: "file:///srv/stacks/mysql"},
		{input: "https://stackhub.com/acme/mysql", kind: Remote, value: "https://stackhub.com/acme/mysql"},
	}

	for _, test := range tests {
		parsed, err := Parse(test.input)
		if err != nil {
			t.Fatalf("Parse(%q) returned error: %v", test.input, err)
		}
		if parsed.Type != test.kind || parsed.Value != test.value {
			t.Fatalf("Parse(%q) = %#v, want type %q value %q", test.input, parsed, test.kind, test.value)
		}
	}
}

func TestParseRejectsInvalidType(t *testing.T) {
	for _, input := range []string{"", "image://", "block://mysql", "vector://mysql", "http://stackhub.com/acme/mysql", "https://stackhub.com", "file://server/mysql", "file:///srv/mysql?version=1"} {
		if _, err := Parse(input); err == nil {
			t.Fatalf("Parse(%q) succeeded", input)
		}
	}
}

func TestName(t *testing.T) {
	for _, test := range []struct {
		input string
		want  string
	}{
		{input: "../mysql", want: "mysql"},
		{input: "file:///srv/stacks/mysql", want: "mysql"},
		{input: "https://stackhub.com/acme/mysql?version=1", want: "mysql"},
	} {
		current, err := Parse(test.input)
		if err != nil {
			t.Fatal(err)
		}
		if got := current.Name(); got != test.want {
			t.Fatalf("Name(%q) = %q, want %q", test.input, got, test.want)
		}
	}
}

func TestLinked(t *testing.T) {
	image, _ := Parse("image://mysql")
	if image.Linked("wordpress/mysql") {
		t.Fatal("typed image resolved as a block")
	}

	local, _ := Parse("../mysql")
	if !local.Linked("wordpress/mysql") {
		t.Fatal("filesystem Block Stack resolved as an image")
	}

	internal, _ := Parse("wordpress/mysql")
	if !internal.Linked("wordpress/worker/mysql") {
		t.Fatal("internal block resolved as an image")
	}
	if internal.Linked("application/mysql") {
		t.Fatal("cross-stack bare source resolved as an internal block")
	}
}

func TestLocation(t *testing.T) {
	base := t.TempDir()
	local, _ := Parse("../mysql")
	location, err := local.Location(filepath.Join(base, "wordpress"))
	if err != nil {
		t.Fatal(err)
	}
	if location != filepath.Join(base, "mysql") {
		t.Fatalf("location = %q", location)
	}

	uri, _ := Parse("file:///srv/stacks/mysql")
	location, err = uri.Location(base)
	if err != nil {
		t.Fatal(err)
	}
	if location != "/srv/stacks/mysql" {
		t.Fatalf("file location = %q", location)
	}
}

func TestRebase(t *testing.T) {
	base := t.TempDir()
	source, _ := Parse("./mysql")
	rebased, err := source.Rebase(base, filepath.Join(base, "wordpress"))
	if err != nil {
		t.Fatal(err)
	}
	if rebased.Value != "../mysql" {
		t.Fatalf("reference = %q", rebased.Value)
	}
}
