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
	if current.control != "wordpress" || current.name != "" {
		t.Fatalf("deployment = %#v", current)
	}
}

func TestParseDomain(t *testing.T) {
	current, err := parse(cli.Args{"wordpress", "wp.home.local"})
	if err != nil {
		t.Fatal(err)
	}
	if current.control != "wordpress" || current.name != "wp.home.local" {
		t.Fatalf("deployment = %#v", current)
	}
}

func TestParseGitHub(t *testing.T) {
	for _, repository := range []string{"github.com/user/repo", "https://github.com/user/repo"} {
		current, err := parse(cli.Args{repository, "demo.microstacks.local"})
		if err != nil || current.control != repository || current.name != "demo.microstacks.local" {
			t.Fatalf("deployment = %#v, error = %v", current, err)
		}
	}
}

func TestParseRejectsRuntime(t *testing.T) {
	for _, target := range []string{"127.2.3.4", "127.2.3.4:1983", "tcp://127.2.3.4:1983", "kubernetes://cluster:6443"} {
		if _, err := parse(cli.Args{"wordpress", target}); err == nil {
			t.Fatalf("parse accepted runtime %q as a domain", target)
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
