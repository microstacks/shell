// Copyright 2026 Infranet, PBC
// Author: Ashish Thakwani
// SPDX-License-Identifier: BUSL-1.1
// Change Date: Four years after first public distribution of this version under BUSL-1.1.
// Change License: MPL-2.0 (see LICENSE).

package e2e

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestSingleNodeLifecycle(t *testing.T) {
	if os.Getenv("MICROSTACKS_E2E") != "1" {
		t.Skip("set MICROSTACKS_E2E=1 to run Docker end-to-end tests")
	}

	root, err := filepath.Abs("..")
	if err != nil {
		t.Fatal(err)
	}
	binary := filepath.Join(t.TempDir(), "stack")
	build := exec.Command("go", "build", "-trimpath", "-o", binary, ".")
	build.Dir = root
	build.Env = os.Environ()
	if output, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build stack: %v\n%s", err, output)
	}

	workspace := t.TempDir()
	domain := fmt.Sprintf("alpha-%d.microstacks.local", time.Now().UnixNano())
	run := runner{binary: binary, directory: workspace, environment: os.Environ()}
	t.Cleanup(func() { _, _ = run.execute(2*time.Minute, "kill", "-r", domain) })

	run.expect(t, time.Minute, "map", "caddy:2", "alpha", "--", "caddy", "reverse-proxy", "--from", ":80", "--to", "127.0.0.1:80")
	run.expect(t, time.Minute, "mount", "--http-port", "80", "nginx:alpine", "alpha/")
	run.expect(t, time.Minute, "import", "redis:alpine", "alpha/redis")

	listing := run.expect(t, 30*time.Second, "ls", "-r", "alpha")
	for _, expected := range []string{"alpha", "alpha/", "alpha/redis", "ROUTER", "COMPONENT", "SERVICE"} {
		if !strings.Contains(listing, expected) {
			t.Fatalf("stack ls output does not contain %q:\n%s", expected, listing)
		}
	}

	run.expect(t, 5*time.Minute, "deploy", "alpha", domain)
	wait(t, 3*time.Minute, func() (string, error) {
		output, err := run.execute(30*time.Second, "ps", "-r", domain)
		if err != nil || strings.Count(output, "running") < 3 {
			return output, fmt.Errorf("vectors are not running: %w", err)
		}
		return output, nil
	})

	run.expect(t, 2*time.Minute, "scale", domain+"/redis")
	run.expect(t, 5*time.Minute, "snap", "-r", domain+"/redis")
	wait(t, 3*time.Minute, func() (string, error) {
		output, err := run.execute(30*time.Second, "ps", "-r", domain+"/redis")
		if err != nil || !strings.Contains(output, domain+"/redis/2") {
			return output, fmt.Errorf("scaled vector is not visible: %w", err)
		}
		return output, nil
	})

	run.expect(t, 2*time.Minute, "kill", "-r", domain)
}

type runner struct {
	binary      string
	directory   string
	environment []string
}

func (current runner) execute(timeout time.Duration, arguments ...string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	command := exec.CommandContext(ctx, current.binary, arguments...)
	command.Dir = current.directory
	command.Env = current.environment
	output, err := command.CombinedOutput()
	if ctx.Err() != nil {
		return string(output), ctx.Err()
	}
	return string(output), err
}

func (current runner) expect(t *testing.T, timeout time.Duration, arguments ...string) string {
	t.Helper()
	output, err := current.execute(timeout, arguments...)
	if err != nil {
		t.Fatalf("stack %s: %v\n%s", strings.Join(arguments, " "), err, output)
	}
	return output
}

func wait(t *testing.T, timeout time.Duration, ready func() (string, error)) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	var output string
	var err error
	for time.Now().Before(deadline) {
		output, err = ready()
		if err == nil {
			return
		}
		time.Sleep(time.Second)
	}
	t.Fatalf("timed out waiting for vectors: %v\n%s", err, output)
}
