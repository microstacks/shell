// Copyright 2026 Infranet Technologies, PBC
// Author: Ashish Thakwani
// SPDX-License-Identifier: BUSL-1.1
// Change Date: Four years after first public distribution of this version under BUSL-1.1.
// Change License: MPL-2.0 (see LICENSE).

// Package discovery selects the CLI endpoint and resolves Vector Map targets.
package discovery

import (
	"fmt"
	"net/url"
	"os"
	platform "runtime"
	"strings"
)

const Docker = "docker"

// Endpoint identifies the one Docker API used by this alpha release.
type Endpoint struct {
	Address string
}

// URL returns a Docker client endpoint. An empty value lets Docker use
// DOCKER_HOST or its native platform socket.
func (endpoint Endpoint) URL() string {
	return strings.TrimSpace(endpoint.Address)
}

// Reference formats a Vector Map address for display.
func (endpoint Endpoint) Reference(address string) string {
	return Docker + "://" + strings.TrimPrefix(address, "/")
}

// Local returns the installed Docker Swarm manager. MICROSTACKS_HOST is
// the supported override. DOCKER_HOST configures native Docker on Linux; on
// macOS it may point to Docker Desktop rather than the Microstacks VM.
func Local() Endpoint {
	if value := strings.TrimSpace(os.Getenv("MICROSTACKS_HOST")); value != "" {
		return Endpoint{Address: value}
	}
	if platform.GOOS == "darwin" {
		return Endpoint{Address: "tcp://127.0.6.7:1983"}
	}
	if value := strings.TrimSpace(os.Getenv("DOCKER_HOST")); value != "" {
		return Endpoint{Address: value}
	}
	return Endpoint{}
}

// Domain derives the default deployment name from a Block Stack name.
func Domain(name string) (string, error) {
	name = strings.Trim(strings.TrimSpace(name), ".")
	if name == "" || strings.ContainsAny(name, "/:@ ") {
		return "", fmt.Errorf("invalid Block Stack name %q", name)
	}
	return Name(name + ".microstacks.local")
}

// Name validates a Vector Map domain.
func Name(value string) (string, error) {
	value = strings.ToLower(strings.TrimSuffix(strings.TrimSpace(value), "."))
	if value == "" || strings.ContainsAny(value, "/:@ ") {
		return "", fmt.Errorf("invalid Vector Map domain %q", value)
	}
	for _, label := range strings.Split(value, ".") {
		if label == "" || len(label) > 63 || strings.HasPrefix(label, "-") || strings.HasSuffix(label, "-") {
			return "", fmt.Errorf("invalid Vector Map domain %q", value)
		}
		for _, character := range label {
			if (character < 'a' || character > 'z') && (character < '0' || character > '9') && character != '-' {
				return "", fmt.Errorf("invalid Vector Map domain %q", value)
			}
		}
	}
	return value, nil
}

// Target is a Vector Map, path, or individual vector on the local runtime.
type Target struct {
	Endpoint Endpoint
	Map      string
	Path     string
}

// Address returns the Docker-side notation understood by the stack module.
func (target Target) Address() string {
	if target.Path == "" {
		return target.Map
	}
	if target.Path == "/" {
		return target.Map + "/"
	}
	return target.Map + "/" + strings.Trim(target.Path, "/")
}

// URI returns a stable user-facing reference.
func (target Target) URI() string {
	return target.Endpoint.Reference(target.Address())
}

// Resolve parses an optional docker:// prefix and separates the map name from
// its vector path. Runtime discovery is deliberately absent in this alpha.
func Resolve(value string) (Target, error) {
	value = strings.TrimSpace(value)
	if strings.HasPrefix(value, Docker+"://") {
		parsed, err := url.Parse(value)
		if err != nil || parsed.Host == "" || parsed.RawQuery != "" || parsed.Fragment != "" {
			return Target{}, fmt.Errorf("invalid vector reference %q", value)
		}
		value = parsed.Host + parsed.EscapedPath()
	} else if strings.Contains(value, "://") {
		return Target{}, fmt.Errorf("only docker:// vector references are supported")
	}
	value = strings.TrimPrefix(value, "/")
	name, path, found := strings.Cut(value, "/")
	name, err := Name(name)
	if err != nil {
		return Target{}, err
	}
	target := Target{Endpoint: Local(), Map: name}
	if found {
		target.Path = strings.Trim(path, "/")
		if target.Path == "" {
			target.Path = "/"
		}
	}
	return target, nil
}
