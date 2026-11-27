// Copyright 2026 Infranet Technologies, PBC
// Author: Ashish Thakwani
// SPDX-License-Identifier: BUSL-1.1
// Change Date: Four years after first public distribution of this version under BUSL-1.1.
// Change License: MPL-2.0 (see LICENSE).

package spec

import (
	"flag"
	"path/filepath"
	"testing"

	dockertypes "github.com/docker/docker/api/types"
	"github.com/docker/docker/api/types/container"
	"github.com/docker/go-connections/nat"
	"github.com/microstacks/stack/block"
	"github.com/urfave/cli"
)

func TestImage(t *testing.T) {
	image := Image("mysql:8")
	if image.Name != "mysql" {
		t.Fatalf("name = %s, want mysql", image.Name)
	}
	if image.Version != "8" {
		t.Fatalf("version = %s, want 8", image.Version)
	}

	latest := Image("mysql")
	if latest.Version != "latest" {
		t.Fatalf("version = %s, want latest", latest.Version)
	}

	registry := Image("localhost:5000/acme/api:v1")
	if registry.Name != "localhost:5000/acme/api" {
		t.Fatalf("name = %s, want localhost:5000/acme/api", registry.Name)
	}
	if registry.Version != "v1" {
		t.Fatalf("version = %s, want v1", registry.Version)
	}
}

func TestEndpointsUseRegisteredDockerRuntimes(t *testing.T) {
	t.Setenv("MICROSTACKS_HOST", "tcp://127.0.6.7:1983")
	got := endpoints()
	if len(got) != 1 || got[0] != "tcp://127.0.6.7:1983" {
		t.Fatalf("endpoints = %v", got)
	}
}

func TestVolume(t *testing.T) {
	cases := []struct {
		name     string
		notation string
		kind     string
		source   string
		target   string
	}{
		{
			name:     "named",
			notation: "mysql_data:/var/lib/mysql",
			kind:     block.Mount.Volume,
			source:   "mysql_data",
			target:   "/var/lib/mysql",
		},
		{
			name:     "absolute",
			notation: "/tmp/mysql:/var/lib/mysql",
			kind:     block.Mount.Bind,
			source:   "/tmp/mysql",
			target:   "/var/lib/mysql",
		},
		{
			name:     "single",
			notation: "mysql_data",
			kind:     block.Mount.Volume,
			source:   "mysql_data",
		},
	}

	for _, current := range cases {
		t.Run(current.name, func(t *testing.T) {
			volume, err := Volume(current.notation)
			if err != nil {
				t.Fatal(err)
			}
			if volume.Type != current.kind {
				t.Fatalf("type = %s, want %s", volume.Type, current.kind)
			}
			if volume.Source != current.source {
				t.Fatalf("source = %s, want %s", volume.Source, current.source)
			}
			if volume.Target != current.target {
				t.Fatalf("target = %s, want %s", volume.Target, current.target)
			}
		})
	}
}

func TestRelative(t *testing.T) {
	volume, err := Volume("./mysql:/var/lib/mysql")
	if err != nil {
		t.Fatal(err)
	}

	if volume.Type != block.Mount.Bind {
		t.Fatalf("type = %s, want %s", volume.Type, block.Mount.Bind)
	}
	if !filepath.IsAbs(volume.Source) {
		t.Fatalf("source = %s, want absolute path", volume.Source)
	}
}

func TestOverride(t *testing.T) {
	volumes := []block.Volume{
		{Type: block.Mount.Volume, Source: "", Target: "/var/lib/mysql"},
		{Type: block.Mount.Volume, Source: "", Target: "/cache"},
	}
	mounts := []block.Volume{
		{Type: block.Mount.Volume, Source: "mysql_data", Target: "/var/lib/mysql"},
	}

	filtered := Override(volumes, mounts)
	if len(filtered) != 1 {
		t.Fatalf("len = %d, want 1", len(filtered))
	}
	if filtered[0].Target != "/cache" {
		t.Fatalf("target = %s, want /cache", filtered[0].Target)
	}
}

func TestDecodeDisablesHealthcheckByDefault(t *testing.T) {
	set := flag.NewFlagSet("spec-test", flag.ContinueOnError)
	for _, current := range Flags() {
		current.Apply(set)
	}

	context := cli.NewContext(cli.NewApp(), set, nil)
	templates, err := Decode(context, dockertypes.ImageInspect{})
	if err != nil {
		t.Fatal(err)
	}

	for _, template := range templates {
		health, ok := template.(block.Health)
		if !ok {
			continue
		}
		if !health.Disabled {
			t.Fatal("healthcheck disabled = false, want true")
		}
		return
	}
	t.Fatal("missing health template")
}

func TestDecodeEnablesHealthcheck(t *testing.T) {
	set := flag.NewFlagSet("spec-test", flag.ContinueOnError)
	for _, current := range Flags() {
		current.Apply(set)
	}
	if err := set.Set("healthcheck", "true"); err != nil {
		t.Fatal(err)
	}

	context := cli.NewContext(cli.NewApp(), set, nil)
	templates, err := Decode(context, dockertypes.ImageInspect{})
	if err != nil {
		t.Fatal(err)
	}

	for _, template := range templates {
		if _, ok := template.(block.Health); ok {
			t.Fatal("health template present, want image healthcheck enabled")
		}
	}
}

func TestDecodeDisablesRestart(t *testing.T) {
	set := flag.NewFlagSet("spec-test", flag.ContinueOnError)
	for _, current := range Flags() {
		current.Apply(set)
	}
	if err := set.Set("no-restart", "true"); err != nil {
		t.Fatal(err)
	}

	context := cli.NewContext(cli.NewApp(), set, nil)
	templates, err := Decode(context, dockertypes.ImageInspect{})
	if err != nil {
		t.Fatal(err)
	}

	target := block.New(block.Image{Name: "admin", Version: "latest"})
	for _, template := range templates {
		var failure error
		target, failure = template.Apply(target)
		if failure != nil {
			t.Fatal(failure)
		}
	}

	if got := target.Inspect().Labels[block.RESTART]; got != block.RESTART_NONE {
		t.Fatalf("restart policy label = %q, want %q", got, block.RESTART_NONE)
	}
}

func TestDecodeMasksEndpoint(t *testing.T) {
	set := flag.NewFlagSet("spec-test", flag.ContinueOnError)
	for _, current := range Flags() {
		current.Apply(set)
	}
	if err := set.Set("mask", "27017/tcp"); err != nil {
		t.Fatal(err)
	}
	if err := set.Set("endpoint", "27019/tcp"); err != nil {
		t.Fatal(err)
	}

	context := cli.NewContext(cli.NewApp(), set, nil)
	templates, err := Decode(context, dockertypes.ImageInspect{
		Config: &container.Config{
			ExposedPorts: map[nat.Port]struct{}{
				"27017/tcp": {},
			},
		},
	})
	if err != nil {
		t.Fatal(err)
	}

	target := block.New(block.Image{Name: "mongo", Version: "latest"})
	for _, template := range templates {
		var failure error
		target, failure = template.Apply(target)
		if failure != nil {
			t.Fatal(failure)
		}
	}

	endpoints := target.Inspect().Endpoints
	if len(endpoints) != 1 {
		t.Fatalf("endpoint length = %d, want 1: %#v", len(endpoints), endpoints)
	}
	if endpoints[0].Port != 27019 || endpoints[0].Protocol != "tcp" {
		t.Fatalf("endpoint = %#v, want 27019/tcp", endpoints[0])
	}
}

func TestEndpointRejectsInvalidValue(t *testing.T) {
	if _, err := Endpoint("mongo"); err == nil {
		t.Fatal("Endpoint(mongo) succeeded, want error")
	}
}

func TestDecodePreservesEqualsInEnvAndLabelValues(t *testing.T) {
	set := flag.NewFlagSet("spec-test", flag.ContinueOnError)
	for _, current := range Flags() {
		current.Apply(set)
	}
	if err := set.Set("env", "GODEBUG=tlsmlkem=0"); err != nil {
		t.Fatal(err)
	}
	if err := set.Set("label", "example=value=with=equals"); err != nil {
		t.Fatal(err)
	}

	context := cli.NewContext(cli.NewApp(), set, nil)
	templates, err := Decode(context, dockertypes.ImageInspect{})
	if err != nil {
		t.Fatal(err)
	}

	var foundEnv bool
	var foundLabel bool
	for _, template := range templates {
		switch current := template.(type) {
		case block.Env:
			if current.Key == "GODEBUG" {
				foundEnv = true
				if current.Value != "tlsmlkem=0" {
					t.Fatalf("env value = %q, want tlsmlkem=0", current.Value)
				}
			}
		case block.ContainerLabel:
			if current.Key == "example" {
				foundLabel = true
				if current.Value != "value=with=equals" {
					t.Fatalf("label value = %q, want value=with=equals", current.Value)
				}
			}
		}
	}
	if !foundEnv {
		t.Fatal("missing env template")
	}
	if !foundLabel {
		t.Fatal("missing label template")
	}
}

func TestLocate(t *testing.T) {
	target, err := locate("mysql:latest")
	if err != nil {
		t.Fatal(err)
	}
	if target.registry != "registry-1.docker.io" {
		t.Fatalf("registry = %s, want registry-1.docker.io", target.registry)
	}
	if target.repository != "library/mysql" {
		t.Fatalf("repository = %s, want library/mysql", target.repository)
	}
	if target.ref != "latest" {
		t.Fatalf("ref = %s, want latest", target.ref)
	}
}

func TestParse(t *testing.T) {
	challenge := parse(`Bearer realm="https://auth.docker.io/token",service="registry.docker.io",scope="repository:library/mysql:pull"`)
	if challenge["realm"] != "https://auth.docker.io/token" {
		t.Fatalf("realm = %s", challenge["realm"])
	}
	if challenge["service"] != "registry.docker.io" {
		t.Fatalf("service = %s", challenge["service"])
	}
	if challenge["scope"] != "repository:library/mysql:pull" {
		t.Fatalf("scope = %s", challenge["scope"])
	}
}

func TestChoose(t *testing.T) {
	manifest, err := choose([]descriptor{
		{Digest: "sha256:darwin", Target: &target{OS: "darwin", Architecture: "arm64"}},
		{Digest: "sha256:linux", Target: &target{OS: "linux", Architecture: "amd64"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if manifest.Digest != "sha256:linux" {
		t.Fatalf("digest = %s, want sha256:linux", manifest.Digest)
	}
}
