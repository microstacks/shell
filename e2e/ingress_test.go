// Copyright 2026 Infranet Technologies, PBC
// Author: Ashish Thakwani
// SPDX-License-Identifier: BUSL-1.1
// Change Date: Four years after first public distribution of this version under BUSL-1.1.
// Change License: MPL-2.0 (see LICENSE).

package e2e

import (
	"fmt"
	"net"
	"strings"
	"testing"
	"time"
)

func ingress(t *testing.T, binary string, environment []string, cluster testbed) {
	t.Helper()
	current := example(t, binary, environment, "ingress")
	defer current.cleanup()
	run, domain := current.run, current.domain
	run.expect(t, time.Minute, "map", "caddy:2", current.control, "--", "caddy", "reverse-proxy", "--from", ":80", "--to", "127.0.0.1:80")
	run.expect(t, time.Minute, "mount", "--env", "NAME=ingress-root", "--endpoint", "4100/tcp", "--command", "sh", "--arguments", "-c", "--arguments", server(4100, false), "alpine:3.22", current.control+"/")
	run.expect(t, 5*time.Minute, "deploy", current.control, domain)
	waitRunning(t, run, domain, 2)
	root := container(t, cluster.manager, domain, "/", "component", 1)

	t.Run("PublicDNS", func(t *testing.T) {
		wait(t, time.Minute, func() (string, error) {
			output, err := command(15*time.Second, "docker", "-H", cluster.manager, "exec", root, "nslookup", "-type=A", "registry-1.docker.io.")
			for _, address := range addresses(output) {
				if address.IsGlobalUnicast() && !address.IsPrivate() && err == nil {
					return output, nil
				}
			}
			return output, fmt.Errorf("public DNS returned no public IPv4 address: %v", err)
		})
	})

	t.Run("RouterReplacement", func(t *testing.T) {
		address := advertised(t, cluster.managerName, domain)
		probe := func() (string, error) {
			output, err := command(10*time.Second, "docker", "exec", cluster.managerName, "wget", "-qO-", "-T", "3", "--header", "Host: "+domain, "http://"+address+"/check")
			if err != nil || !strings.Contains(output, "ingress-root /check") {
				return output, fmt.Errorf("edge HTTP at %s did not reach the root component: %v", address, err)
			}
			return output, nil
		}
		wait(t, time.Minute, probe)
		router := container(t, cluster.manager, domain, domain, "gateway", 1)
		replace(t, cluster.manager, router)
		wait(t, time.Minute, probe)
	})

	t.Run("DirectTransportRouter", func(t *testing.T) {
		direct(t, binary, environment, cluster, false)
	})
	t.Run("DirectTransportRouterWithRoot", func(t *testing.T) {
		direct(t, binary, environment, cluster, true)
	})
	t.Run("SpecificHostIP", func(t *testing.T) {
		directIP(t, binary, environment, cluster, false)
	})
	t.Run("AllIPv4Interfaces", func(t *testing.T) {
		directIP(t, binary, environment, cluster, true)
	})
	t.Run("WildcardHTTPWithDependency", func(t *testing.T) {
		wildcardHTTP(t, binary, environment, cluster)
	})
}

func wildcardHTTP(t *testing.T, binary string, environment []string, cluster testbed) {
	t.Helper()
	current := example(t, binary, environment, "wildcard-http")
	current.domain = current.control + ".microstacks.local"
	defer current.cleanup()
	run := current.run
	run.expect(t, time.Minute, "map", "caddy:2", current.control,
		"--", "caddy", "reverse-proxy", "--from", ":80", "--to", "127.0.0.1:80")
	run.expect(t, time.Minute, "mount", "--env", "NAME=web", "--endpoint", "4100/tcp",
		"alpine:3.22", current.control+"/", "--", "sh", "-c", server(4100, false))
	// The TCP readiness probe can overlap the one-shot HTTP request. A serial
	// nc listener can drop the second connection while serving the first.
	const modelServer = `printf '%s\n' 'server {
		listen 11434;
		location = /api/tags { return 200 "model /api/tags"; }
	}' > /etc/nginx/conf.d/default.conf
	exec nginx -g 'daemon off;'`
	run.expect(t, time.Minute, "import", "--mask", "80/tcp", "--endpoint", "11434/tcp",
		"nginx:alpine", current.control+"/ollama", "--", "sh", "-ec", modelServer)
	const models = "http://127.0.0.1:11434/api/tags"
	run.expect(t, time.Minute, "import", "--no-restart", "--require", "127.0.0.1:11434",
		"alpine:3.22", current.control+"/download", "--", "wget", "-qO-", "-T", "5", models)
	run.expect(t, time.Minute, "import", "./"+current.control+"/ollama", current.control+"/download/ollama")
	run.expect(t, 5*time.Minute, "deploy", current.control, "0.0.0.0")
	waitRunning(t, run, current.domain, 3)

	address := strings.TrimSpace(dock(t, time.Minute, "inspect", "-f",
		"{{range .NetworkSettings.Networks}}{{.IPAddress}}{{end}}", cluster.managerName))
	edgeRequest(t, cluster.managerName, address, address, "/", "web /")
	web := container(t, cluster.manager, current.domain, "/", "component", 1)
	eventually(t, cluster.manager, web, "model /api/tags", time.Minute, "wget", "-qO-", "-T", "5", models)
	wait(t, time.Minute, func() (string, error) {
		output, err := run.execute(10*time.Second, "logs", "-n", "80", current.domain+"/download/1")
		if err != nil || !strings.Contains(output, "model /api/tags") {
			return output, fmt.Errorf("one-shot job did not reach the linked provider: %v", err)
		}
		return output, nil
	})
}

func directIP(t *testing.T, binary string, environment []string, cluster testbed, wildcard bool) {
	t.Helper()
	current := example(t, binary, environment, "direct-ip")
	current.domain = current.control + ".microstacks.local"
	defer current.cleanup()
	address := strings.TrimSpace(dock(t, time.Minute, "inspect", "-f",
		"{{range .NetworkSettings.Networks}}{{.IPAddress}}{{end}}", cluster.managerName))
	if net.ParseIP(address) == nil {
		t.Fatalf("manager has no usable IP address: %q", address)
	}
	run := current.run
	target := address
	if wildcard {
		target = "0.0.0.0"
	}
	run.expect(t, time.Minute, "map", "redis:alpine", current.control)
	run.expect(t, 5*time.Minute, "deploy", current.control, target)
	waitRunning(t, run, current.domain, 1)

	probe := func(ip string) (string, error) {
		return command(10*time.Second, "docker", "exec", cluster.managerName, "sh", "-c",
			`printf 'PING\r\n' | nc -w 3 "$1" 6379`, "redis-probe", ip)
	}
	expect := func(ip string) {
		wait(t, time.Minute, func() (string, error) {
			output, err := probe(ip)
			if err != nil || !strings.Contains(output, "+PONG") {
				return output, fmt.Errorf("router did not reply on %s: %v", ip, err)
			}
			return output, nil
		})
	}
	expect(address)
	if wildcard {
		expect("127.0.0.1")
		return
	}
	if output, err := probe("127.0.0.1"); err == nil {
		t.Fatalf("router also accepted a connection on 127.0.0.1: %s", output)
	}
}

func direct(t *testing.T, binary string, environment []string, cluster testbed, mounted bool) {
	t.Helper()
	current := example(t, binary, environment, "direct-router")
	defer current.cleanup()
	run, domain := current.run, current.domain
	steps := checks{t: t, run: run}
	steps.command("Map Redis as direct router", "map", "redis:alpine", current.control)
	count := 1
	if mounted {
		steps.command("Mount endpoint-free child under direct router", "mount", "alpine:3.22", current.control+"/", "--", "sleep", "infinity")
		count++
	}
	run.expect(t, 5*time.Minute, "deploy", current.control, domain)
	waitRunning(t, run, domain, count)
	address := advertised(t, cluster.managerName, domain)
	t.Run("Router endpoint is forwarded directly", func(t *testing.T) {
		wait(t, time.Minute, func() (string, error) {
			output, err := command(10*time.Second, "docker", "exec", cluster.managerName, "sh", "-c", `printf 'PING\r\n' | nc -w 3 "$1" 6379`, "redis-probe", address)
			if err != nil || !strings.Contains(output, "+PONG") {
				return output, fmt.Errorf("edge TCP at %s did not reach the Redis router: %v", address, err)
			}
			return output, nil
		})
	})
}

func advertised(t *testing.T, host, domain string) string {
	t.Helper()
	var address string
	wait(t, time.Minute, func() (string, error) {
		output, err := command(10*time.Second, "docker", "exec", host, "nslookup", "-type=A", domain+".", "127.0.0.1")
		for _, candidate := range addresses(output) {
			if err == nil && candidate.IsLoopback() {
				address = candidate.String()
				return output, nil
			}
		}
		return output, fmt.Errorf("edge DNS has not registered the loopback address for %s: %v", domain, err)
	})
	return address
}

func edgeRequest(t *testing.T, host, domain, address, path, expected string) {
	t.Helper()
	wait(t, time.Minute, func() (string, error) {
		output, err := command(10*time.Second, "docker", "exec", host, "wget", "-qO-", "-T", "3", "--header", "Host: "+domain, "http://"+address+path)
		if err != nil || !strings.Contains(output, expected) {
			return output, fmt.Errorf("edge route %s did not return %q: %v", path, expected, err)
		}
		return output, nil
	})
}

func addresses(output string) []net.IP {
	var result []net.IP
	_, answers, found := strings.Cut(output, "Name:")
	if !found {
		return nil
	}
	for _, field := range strings.Fields(answers) {
		if address := net.ParseIP(field).To4(); address != nil {
			result = append(result, address)
		}
	}
	return result
}
