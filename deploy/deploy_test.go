// Copyright 2026 Infranet Technologies, PBC
// Author: Ashish Thakwani
// SPDX-License-Identifier: BUSL-1.1
// Change Date: Four years after first public distribution of this version under BUSL-1.1.
// Change License: MPL-2.0 (see LICENSE).

package deploy

import (
	"testing"

	"github.com/urfave/cli"
)

func TestParseRequiresArguments(t *testing.T) {
	if _, err := parse(cli.Args{}); err == nil {
		t.Fatal("parse accepted a deployment without a domain")
	}
}

func TestParseAllowsDefaultDomain(t *testing.T) {
	current, err := parse(cli.Args{"wordpress"})
	if err != nil {
		t.Fatal(err)
	}
	if current.control != "wordpress" || current.name != "" || current.address != "" {
		t.Fatalf("deployment = %#v", current)
	}
}

func TestParsePreservesFilesystemPath(t *testing.T) {
	for _, path := range []string{".", "..", "checkout."} {
		current, err := parse(cli.Args{path, "demo.microstacks.local"})
		if err != nil || current.control != path {
			t.Errorf("parse(%q) = %+v, %v; want path unchanged", path, current, err)
		}
	}
}

func TestParseDomain(t *testing.T) {
	current, err := parse(cli.Args{"wordpress", "WP.Home.LOCAL."})
	if err != nil {
		t.Fatal(err)
	}
	if current.control != "wordpress" || current.name != "wp.home.local" || current.address != "" {
		t.Fatalf("deployment = %#v", current)
	}
}

func TestParseRemoteSource(t *testing.T) {
	for _, repository := range []string{
		"github.com/user/repo", "https://github.com/user/repo",
		"stackhub.cloud/user/stack", "https://stackhub.cloud/user/stack",
	} {
		current, err := parse(cli.Args{repository, "demo.microstacks.local"})
		if err != nil || current.control != repository || current.name != "demo.microstacks.local" {
			t.Fatalf("deployment = %#v, error = %v", current, err)
		}
	}
}

func TestParseIPAddress(t *testing.T) {
	for input, expected := range map[string]string{
		"0.0.0.0":      "0.0.0.0",
		"192.168.1.50": "192.168.1.50",
		"127.2.3.4":    "127.2.3.4",
		"[fd00::2]":    "fd00::2",
		"::1":          "::1",
	} {
		current, err := parse(cli.Args{"github.com/user/repo", input})
		if err != nil || current.control != "github.com/user/repo" || current.name != "" || current.address != expected {
			t.Errorf("parse(%q) = %+v, %v; want address %s and a default name", input, current, err, expected)
		}
	}
}

func TestParseRejectsUnsupportedTargets(t *testing.T) {
	for _, target := range []string{
		"example.com", "localhost", "::", "224.0.0.1", "255.255.255.255",
		"127.2.3.4:1983", "tcp://127.2.3.4:1983", "kubernetes://cluster:6443",
	} {
		if _, err := parse(cli.Args{"wordpress", target}); err == nil {
			t.Errorf("parse accepted unsupported target %q", target)
		}
	}
}

func TestPrivateFlagIsNotAvailable(t *testing.T) {
	for _, flag := range Cmd.Flags {
		if flag.GetName() == "private" {
			t.Fatal("deploy command exposes obsolete --private flag")
		}
	}
}
