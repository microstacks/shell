// Copyright 2026 Infranet Technologies, PBC
// Author: Ashish Thakwani
// SPDX-License-Identifier: BUSL-1.1
// Change Date: Four years after first public distribution of this version under BUSL-1.1.
// Change License: MPL-2.0 (see LICENSE).

package e2e

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestColdQwenDeploy(t *testing.T) {
	if os.Getenv("MICROSTACKS_E2E_COLD_QWEN") != "1" {
		t.Skip("set MICROSTACKS_E2E_COLD_QWEN=1 to download Qwen on a fresh Swarm")
	}

	binary := build(t)
	overlay := bootstrap(t)
	cluster := provision(t, overlay)
	ollama := os.Getenv("MICROSTACKS_E2E_OLLAMA_IMAGE")
	if ollama == "" {
		ollama = "ollama/ollama:0.32.5"
		prefetch(t, cluster, ollama)
	} else {
		archive := filepath.Join(t.TempDir(), "ollama.tar")
		dock(t, 2*time.Minute, "image", "save", "-o", archive, ollama)
		dock(t, 2*time.Minute, "-H", cluster.manager, "image", "load", "-i", archive)
	}

	env := append(os.Environ(), "MICROSTACKS_HOST="+cluster.manager, "MICROSTACKS_OVERLAY_IMAGE="+overlay)
	current := example(t, binary, env, "cold-qwen")
	run, stack, domain := current.run, current.control, current.domain
	model := "qwen2.5:0.5b"
	job := domain + "/download/1"
	defer func() {
		if t.Failed() {
			for _, vector := range []string{job, domain + "/ollama/1"} {
				output, _ := run.execute(15*time.Second, "logs", "-n", "80", vector)
				t.Logf("%s logs:\n%s", vector, output)
			}
		}
		current.cleanup()
	}()

	run.expect(t, time.Minute, "map", "caddy:2", stack,
		"--", "caddy", "reverse-proxy", "--from", ":80", "--to", "127.0.0.1:80")
	run.expect(t, time.Minute, "mount", "alpine:3.22", stack+"/", "--", "sleep", "infinity")
	run.expect(t, 5*time.Minute, "import", "--env", "GODEBUG=tlsmlkem=0", ollama, stack+"/ollama")
	run.expect(t, time.Minute, "import", "--no-restart", "--mask", "11434/tcp", "--require", "127.0.0.1:11434",
		"--env", "OLLAMA_HOST=http://127.0.0.1:11434", ollama, stack+"/download", "--", "ollama", "pull", model)
	run.expect(t, time.Minute, "import", "./"+stack+"/ollama", stack+"/download/ollama")
	run.expect(t, 10*time.Minute, "deploy", stack, domain)

	wait(t, 5*time.Minute, func() (string, error) {
		output, err := run.execute(15*time.Second, "logs", "-n", "120", job)
		if strings.Contains(output, "child process exited: exit status 1") {
			t.Fatalf("Qwen pull job failed:\n%s", output)
		}
		for _, marker := range []string{"verifying sha256 digest", "writing manifest", "success"} {
			if err != nil || !strings.Contains(output, marker) {
				return output, fmt.Errorf("cold pull has not reported %q: %v", marker, err)
			}
		}
		return output, nil
	})
	t.Log("The one-shot job verified the downloaded Qwen blobs, wrote the manifest, and reported success")

	output := wait(t, 2*time.Minute, func() (string, error) {
		id, err := command(10*time.Second, "docker", "-H", cluster.manager, "ps", "-q",
			"--filter", "label=com.microstacks.vector.map="+domain, "--filter", "ancestor=alpine:3.22")
		id = strings.TrimSpace(id)
		if err != nil || id == "" || strings.Contains(id, "\n") {
			return id, fmt.Errorf("find the consumer container: %v", err)
		}
		output, err := command(10*time.Second, "docker", "-H", cluster.manager, "exec", id,
			"wget", "-qO-", "-T", "5", "http://127.0.0.1:11434/api/tags")
		if err != nil || !strings.Contains(output, model) {
			return output, fmt.Errorf("consumer has not listed %s through its virtual endpoint: %v", model, err)
		}
		return output, nil
	})
	t.Logf("Fresh deployment listed the downloaded model through the virtual endpoint: %s", output)
}
