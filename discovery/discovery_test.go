// Copyright 2026 Infranet Technologies, PBC
// Author: Ashish Thakwani
// SPDX-License-Identifier: BUSL-1.1
// Change Date: Four years after first public distribution of this version under BUSL-1.1.
// Change License: MPL-2.0 (see LICENSE).

package discovery

import (
	"runtime"
	"testing"
)

func TestLocalPrecedence(t *testing.T) {
	t.Setenv("MICROSTACKS_HOST", " tcp://127.0.0.1:1983 ")
	t.Setenv("DOCKER_HOST", "tcp://127.0.0.1:2375")
	if endpoint := Local().URL(); endpoint != "tcp://127.0.0.1:1983" {
		t.Fatalf("explicit runtime = %q", endpoint)
	}
	t.Setenv("MICROSTACKS_HOST", "")
	t.Setenv("DOCKER_HOST", "unix:///Users/example/.docker/run/docker.sock")
	want := "unix:///Users/example/.docker/run/docker.sock"
	if runtime.GOOS == "darwin" {
		want = "tcp://127.0.6.7:1983"
	}
	if endpoint := Local().URL(); endpoint != want {
		t.Fatalf("runtime with DOCKER_HOST set = %q, want %q", endpoint, want)
	}
	t.Setenv("DOCKER_HOST", "")
	want = ""
	if runtime.GOOS == "darwin" {
		want = "tcp://127.0.6.7:1983"
	}
	if endpoint := Local().URL(); endpoint != want {
		t.Fatalf("platform runtime = %q, want %q", endpoint, want)
	}
}

func TestDomainUsesLocalNamespace(t *testing.T) {
	got, err := Domain("wordpress")
	if err != nil {
		t.Fatal(err)
	}
	if got != "wordpress.microstacks.local" {
		t.Fatalf("Domain() = %q", got)
	}
}

func TestResolveDockerVector(t *testing.T) {
	t.Setenv("MICROSTACKS_HOST", "tcp://127.0.0.1:2375")
	target, err := Resolve("docker://wordpress.microstacks.local/mysql/2")
	if err != nil {
		t.Fatal(err)
	}
	if target.Map != "wordpress.microstacks.local" || target.Path != "mysql/2" || target.Endpoint.URL() != "tcp://127.0.0.1:2375" {
		t.Fatalf("target = %#v", target)
	}
	if target.Address() != "wordpress.microstacks.local/mysql/2" {
		t.Fatalf("Address() = %q", target.Address())
	}
}

func TestResolveRejectsOtherRuntimes(t *testing.T) {
	if _, err := Resolve("k3s://wordpress.example"); err == nil {
		t.Fatal("Resolve accepted a Kubernetes target")
	}
}
