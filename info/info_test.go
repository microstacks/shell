// Copyright 2026 Infranet Technologies, PBC
// Author: Ashish Thakwani
// SPDX-License-Identifier: BUSL-1.1
// Change Date: Four years after first public distribution of this version under BUSL-1.1.
// Change License: MPL-2.0 (see LICENSE).

package info

import (
	"bytes"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/urfave/cli"
)

func TestHealth(t *testing.T) {
	for _, fixture := range []struct {
		name, swarm, health string
		status              int
	}{
		{"manager", `{"LocalNodeState":"active","ControlAvailable":true}`, "healthy", http.StatusOK},
		{"worker", `{"LocalNodeState":"active","ControlAvailable":false}`, "not ready", http.StatusOK},
		{"standalone", `{"LocalNodeState":"inactive"}`, "not ready", http.StatusOK},
		{"api error", "", "unavailable", http.StatusServiceUnavailable},
	} {
		t.Run(fixture.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
				switch {
				case request.URL.Path == "/_ping":
					writer.Header().Set("API-Version", "1.47")
					fmt.Fprint(writer, "OK")
				case strings.HasSuffix(request.URL.Path, "/info"):
					if fixture.status != http.StatusOK {
						http.Error(writer, `{"message":"Docker API is unavailable"}`, fixture.status)
						return
					}
					fmt.Fprintf(writer, `{"Swarm":%s}`, fixture.swarm)
				default:
					t.Errorf("unexpected request %s", request.URL.Path)
					http.NotFound(writer, request)
				}
			}))
			defer server.Close()

			endpoint := "tcp://" + server.Listener.Addr().String()
			t.Setenv("MICROSTACKS_HOST", endpoint)
			application := cli.NewApp()
			var output bytes.Buffer
			application.Writer = &output
			application.Commands = []cli.Command{Cmd}
			err := application.Run([]string{"stack", "info"})
			if (err == nil) != (fixture.health == "healthy") {
				t.Fatalf("info returned %v, want health %s", err, fixture.health)
			}
			want := "Runtime: docker\nAPI endpoint: " + endpoint + "\nHealth: " + fixture.health + "\n"
			if output.String() != want {
				t.Fatalf("info output = %q, want %q", output.String(), want)
			}
		})
	}
}
