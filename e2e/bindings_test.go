// Copyright 2026 Infranet Technologies, PBC
// Author: Ashish Thakwani
// SPDX-License-Identifier: BUSL-1.1
// Change Date: Four years after first public distribution of this version under BUSL-1.1.
// Change License: MPL-2.0 (see LICENSE).

package e2e

import (
	"fmt"
	"net"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"
)

func bindings(t *testing.T, binary string, environment []string, cluster testbed) {
	t.Helper()
	workspace := t.TempDir()
	domain := fmt.Sprintf("bindings-%d.microstacks.local", time.Now().UnixNano())
	run := runner{binary: binary, directory: workspace, environment: environment}
	t.Cleanup(func() { _, _ = run.execute(2*time.Minute, "kill", "-r", domain) })

	run.expect(t, time.Minute, "map", "caddy:2", "bindings")
	run.expect(t, time.Minute, "mount", "alpine:3.22", "bindings/", "--", "sleep", "infinity")
	run.expect(t, time.Minute,
		"mount", "--endpoint", "4110/tcp", "--command", "sh", "--arguments", "-c",
		"--arguments", server(4110, false), "alpine:3.22", "bindings/v4")
	run.expect(t, time.Minute, "mount", "nginx:alpine", "bindings/nginx")
	run.expect(t, time.Minute,
		"import", "--endpoint", "4111/tcp", "--command", "sh", "--arguments", "-c",
		"--arguments", hold(4111), "alpine:3.22", "bindings/tcp")
	run.expect(t, 5*time.Minute, "deploy", "bindings", domain)
	waitRunning(t, run, domain, 5)

	root := container(t, cluster.manager, domain, "/", "component", 1)
	v4 := container(t, cluster.manager, domain, "/v4", "component", 1)
	nginx := container(t, cluster.manager, domain, "/nginx", "component", 1)
	tcp := container(t, cluster.manager, domain, "/tcp", "service", 1)

	t.Run("IPv4AndDualStack", func(t *testing.T) {
		socket(t, cluster.manager, v4, 4110, false)
		socket(t, cluster.manager, nginx, 80, true)
		logs := dock(t, time.Minute, "-H", cluster.manager, "logs", nginx)
		if strings.Contains(logs, "bind() to [::]:80 failed") {
			t.Fatalf("dual-stack nginx reported an IPv6 bind failure:\n%s", logs)
		}
	})

	t.Run("TCPSource", func(t *testing.T) {
		client := strings.TrimSpace(dock(t, time.Minute,
			"-H", cluster.manager, "run", "-d", "--rm", "--network", "container:"+root,
			"alpine:3.22", "sh", "-c", "while true; do wget -q -T 2 -O- http://127.0.0.1:4111/ >/dev/null 2>&1 || true; sleep 1; done"))
		t.Cleanup(func() { _, _ = command(time.Minute, "docker", "-H", cluster.manager, "rm", "-f", client) })
		preserved(t, cluster.manager, tcp, 4111)
	})

	t.Run("HTTPProxySource", func(t *testing.T) {
		request(t, cluster.manager, root, "/v4/check", " /check")
		pattern := regexp.MustCompile(`socket: dial backend ok [^ ]+ for virtual [^ ]+ .* local=([0-9.]+):[0-9]+ remote=[0-9.]+:4110`)
		wait(t, time.Minute, func() (string, error) {
			logs, err := command(15*time.Second, "docker", "-H", cluster.manager, "logs", v4)
			for _, match := range pattern.FindAllStringSubmatch(logs, -1) {
				if address := net.ParseIP(match[1]); err == nil && address != nil && !address.IsLoopback() {
					return logs, nil
				}
			}
			return logs, fmt.Errorf("HTTP backend did not use a non-loopback source: %v", err)
		})
	})

	run.expect(t, 2*time.Minute, "kill", "-r", domain)
	run.expect(t, time.Minute, "rm", "-r", "bindings")
}

func hold(port int) string {
	return fmt.Sprintf("while true; do { read line; printf 'HTTP/1.1 200 OK\\r\\nContent-Length: 2\\r\\nConnection: keep-alive\\r\\n\\r\\nok'; sleep 30; } | nc -lp %d; done", port)
}

func socket(t *testing.T, manager, container string, port int, wildcard bool) {
	t.Helper()
	hex := fmt.Sprintf("%04X", port)
	output := wait(t, time.Minute, func() (string, error) {
		current, err := command(15*time.Second, "docker", "-H", manager, "exec", container, "sh", "-c", "cat /proc/net/tcp /proc/net/tcp6")
		if err != nil {
			return current, err
		}
		for _, line := range strings.Split(current, "\n") {
			fields := strings.Fields(line)
			if len(fields) < 4 || !strings.HasSuffix(fields[1], ":"+hex) || fields[3] != "0A" {
				continue
			}
			address := strings.Split(fields[1], ":")[0]
			zero := address == "00000000" || address == "00000000000000000000000000000000"
			loopback := len(address) == 8 && strings.HasSuffix(address, "7F")
			if wildcard && zero || !wildcard && !zero && !loopback {
				return current, nil
			}
		}
		return current, fmt.Errorf("port %d wildcard=%t listener not found", port, wildcard)
	})
	if output == "" {
		t.Fatalf("empty socket table for %s", container)
	}
}

func preserved(t *testing.T, manager, container string, port int) {
	t.Helper()
	backend := regexp.MustCompile(fmt.Sprintf(`dialing backend ([0-9.]+:%d) .* source=127\.0\.0\.1:([0-9]+)`, port))
	connected := regexp.MustCompile(fmt.Sprintf(`socket: dial backend ok [^ ]+ for virtual [^ ]+ .* local=127\.0\.0\.1:([0-9]+) remote=[0-9.]+:%d`, port))
	wait(t, time.Minute, func() (string, error) {
		logs, err := command(15*time.Second, "docker", "-H", manager, "logs", container)
		if err != nil {
			return logs, err
		}
		sources := backend.FindAllStringSubmatch(logs, -1)
		locals := connected.FindAllStringSubmatch(logs, -1)
		for _, source := range sources {
			for _, local := range locals {
				if source[2] == local[1] {
					if _, err := strconv.Atoi(source[2]); err != nil {
						return logs, err
					}
					return logs, nil
				}
			}
		}
		return logs, fmt.Errorf("virtual source tuple was not preserved")
	})
}
