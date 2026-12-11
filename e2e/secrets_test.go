// Copyright 2026 Infranet Technologies, PBC
// Author: Ashish Thakwani
// SPDX-License-Identifier: BUSL-1.1
// Change Date: Four years after first public distribution of this version under BUSL-1.1.
// Change License: MPL-2.0 (see LICENSE).

package e2e

import (
	"fmt"
	"os"
	"strings"
	"testing"
	"time"
)

func TestSecretHandoffOnFreshSwarm(t *testing.T) {
	if os.Getenv("MICROSTACKS_E2E") != "1" {
		t.Skip("set MICROSTACKS_E2E=1 to test secret handoff on Docker Swarm")
	}

	binary := build(t)
	image := bootstrap(t)
	cluster := provision(t, image)
	prefetch(t, cluster, "caddy:2", "alpine:3.22")
	env := append(os.Environ(), "MICROSTACKS_HOST="+cluster.manager, "MICROSTACKS_OVERLAY_IMAGE="+image)
	current := example(t, binary, env, "secret-handoff")
	defer current.cleanup()

	// Hold the generator open after writing its file. Overlay must publish
	// only after the generator exits, even with a waiting parent connection.
	const generate = `
umask 077
od -An -N32 -tx1 /dev/urandom | tr -d ' \n' > /tmp/fixture-token
{ printf '{"token":"'; cat /tmp/fixture-token; printf '"}\n'; } > /tmp/fixture-secret.json
while [ ! -f /tmp/finish-generation ]; do sleep 1; done
`
	const consume = `
test -n "\$HANDOFF_TOKEN"
printf %s "\$HANDOFF_TOKEN" | sha256sum | cut -d ' ' -f 1 > /tmp/received-digest
exec sleep infinity
`

	run, stack, domain := current.run, current.control, current.domain
	run.expect(t, time.Minute, "map", "caddy:2", stack,
		"--", "caddy", "reverse-proxy", "--from", ":80", "--to", "127.0.0.1:80")
	run.expect(t, time.Minute, "mount", "--env", "HANDOFF_TOKEN=secret://127.0.0.1:7373/token",
		"alpine:3.22", stack+"/", "--", "sh", "-ec", consume)
	run.expect(t, time.Minute, "import", "--endpoint", "7373/tcp",
		"--env", "MICROSTACKS_SECRET_PORT=7373", "--env", "MICROSTACKS_SECRET_FILE=/tmp/fixture-secret.json",
		"alpine:3.22", stack+"/secrets", "--", "sh", "-ec", generate)
	run.expect(t, 5*time.Minute, "deploy", stack, domain)
	waitRunning(t, run, domain, 3)

	parent := container(t, cluster.manager, domain, "/", "component", 1)
	child := container(t, cluster.manager, domain, "/secrets", "service", 1)
	eventually(t, cluster.manager, child, "generated", time.Minute,
		"sh", "-ec", "test -s /tmp/fixture-secret.json; echo generated")
	// The parent must already have a connection to the virtual endpoint
	// (127.0.0.1:7373, shown as 0100007F:1CCD in /proc/net/tcp).
	eventually(t, cluster.manager, parent, "connected", time.Minute,
		"awk", `$3 == "0100007F:1CCD" && $4 == "01" { print "connected" }`, "/proc/net/tcp")
	dock(t, time.Minute, "-H", cluster.manager, "exec", parent, "test", "!", "-e", "/tmp/received-digest")
	dock(t, time.Minute, "-H", cluster.manager, "exec", child, "test", "!", "-e", "/tmp/fixture-secret.json.ready")

	expected := strings.TrimSpace(dock(t, time.Minute, "-H", cluster.manager, "exec", child,
		"sh", "-ec", "sha256sum /tmp/fixture-token | cut -d ' ' -f 1"))
	if len(expected) != 64 {
		t.Fatal("generator did not produce a SHA-256 digest")
	}
	dock(t, time.Minute, "-H", cluster.manager, "exec", child, "touch", "/tmp/finish-generation")
	wait(t, time.Minute, func() (string, error) {
		result, err := command(10*time.Second, "docker", "-H", cluster.manager, "exec", parent, "cat", "/tmp/received-digest")
		if err != nil {
			return "", fmt.Errorf("parent has not started: %w", err)
		}
		if strings.TrimSpace(result) != expected {
			return "", fmt.Errorf("parent did not receive the generated secret")
		}
		return "parent received the generated secret", nil
	})
	dock(t, time.Minute, "-H", cluster.manager, "exec", child, "test", "-f", "/tmp/fixture-secret.json.ready")
}
