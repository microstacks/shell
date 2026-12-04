// Copyright 2026 Infranet Technologies, PBC
// Author: Ashish Thakwani
// SPDX-License-Identifier: BUSL-1.1
// Change Date: Four years after first public distribution of this version under BUSL-1.1.
// Change License: MPL-2.0 (see LICENSE).

package e2e

import (
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"testing"
	"time"
)

func TestInstalledRuntimeSmoke(t *testing.T) {
	if os.Getenv("MICROSTACKS_E2E_HOST") != "1" {
		t.Skip("set MICROSTACKS_E2E_HOST=1 to probe an installed macOS runtime")
	}
	if runtime.GOOS != "darwin" {
		t.Skip("the installed-runtime smoke test exercises the macOS resolver")
	}

	binary, err := exec.LookPath("stack")
	if err != nil {
		t.Fatal(err)
	}
	domain := fmt.Sprintf("installed-smoke-%d.microstacks.local", time.Now().UnixNano())
	run := runner{binary: binary, directory: t.TempDir(), environment: os.Environ()}
	steps := checks{t: t, run: run}
	steps.command("Installed CLI reports its version", "--version")
	steps.command("Installed runtime lists Vector Maps", "ps")
	steps.command("Create smoke router", "map", "caddy:2", "smoke", "--", "caddy", "reverse-proxy", "--from", ":80", "--to", "127.0.0.1:80")
	steps.command("Mount smoke root", "mount", "--env", "NAME=installed-host", "--endpoint", "4100/tcp",
		"--command", "sh", "--arguments", "-c", "--arguments", server(4100, false), "alpine:3.22", "smoke/")
	t.Cleanup(func() { _, _ = run.execute(time.Minute, "kill", "-r", domain) })
	steps.command("Stage smoke Vector Map", "deploy", "--stage", "smoke", domain)
	steps.step("Staged name does not resolve to the LAN address", func(t *testing.T) {
		wait(t, time.Minute, func() (string, error) {
			addresses, err := net.LookupIP(domain)
			if err != nil {
				return "", err
			}
			for _, address := range addresses {
				if ip := address.To4(); ip != nil && !ip.IsLoopback() {
					return fmt.Sprint(addresses), fmt.Errorf("staged name resolved to a non-loopback address: %s", ip)
				}
			}
			for _, address := range addresses {
				if ip := address.To4(); ip != nil && ip.IsLoopback() {
					return fmt.Sprint(addresses), nil
				}
			}
			return fmt.Sprint(addresses), fmt.Errorf("staged name has no loopback address")
		})
	})
	steps.command("Start smoke Vector Map", "snap", "-r", domain)
	steps.running("Installed runtime runs the router and root", domain, 2)
	steps.step("Running vectors show the Sandbox node name", func(t *testing.T) {
		for _, line := range strings.Split(strings.TrimSpace(steps.output), "\n")[1:] {
			fields := strings.Fields(line)
			if len(fields) < 3 || fields[2] != "sandbox" {
				t.Fatalf("expected sandbox in the NODE column:\n%s", steps.output)
			}
		}
		t.Logf("stack ps -r %s:\n%s", domain, steps.output)
	})
	steps.step("macOS resolves and serves the ingress hostname", func(t *testing.T) {
		transport := &http.Transport{}
		defer transport.CloseIdleConnections()
		client := &http.Client{Transport: transport, Timeout: 5 * time.Second}
		wait(t, time.Minute, func() (string, error) {
			response, err := client.Get("http://" + domain + "/check")
			if err != nil {
				return "", err
			}
			defer response.Body.Close()
			body, err := io.ReadAll(io.LimitReader(response.Body, 4096))
			if err == nil && (response.StatusCode != http.StatusOK || !strings.Contains(string(body), "installed-host /check")) {
				err = fmt.Errorf("unexpected response: %s", response.Status)
			}
			return string(body), err
		})
	})
	steps.command("Remove smoke Vector Map", "kill", "-r", domain)
	steps.reject("Removed smoke Vector Map is not listed", "ps", domain)
}
