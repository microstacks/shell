// Copyright 2026 Infranet Technologies, PBC
// Author: Ashish Thakwani
// SPDX-License-Identifier: BUSL-1.1
// Change Date: Four years after first public distribution of this version under BUSL-1.1.
// Change License: MPL-2.0 (see LICENSE).

package info

import (
	"context"
	"fmt"
	"time"

	"github.com/docker/docker/api/types/swarm"
	backend "github.com/docker/docker/client"
	"github.com/microstacks/shell/engine"
	"github.com/microstacks/shell/runtime"
	"github.com/urfave/cli"
)

var Cmd = cli.Command{
	Name:      "info",
	Usage:     "Show runtime, API endpoint, and health",
	ArgsUsage: " ",
	Action:    action,
}

func action(command *cli.Context) error {
	if command.NArg() != 0 {
		return fmt.Errorf("stack info takes no arguments")
	}

	endpoint := runtime.Local().URL()
	client, err := engine.Connect(endpoint)
	if endpoint == "" {
		endpoint = backend.DefaultDockerHost
	}
	health := "unavailable"
	if err == nil {
		defer client.Close()
		endpoint = client.DaemonHost()
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		status, failure := client.Info(ctx)
		if failure != nil {
			err = failure
		} else if status.Swarm.LocalNodeState != swarm.LocalNodeStateActive || !status.Swarm.ControlAvailable {
			health = "not ready"
			err = fmt.Errorf("the Docker API is reachable but this node is not an active Swarm manager")
		} else {
			health = "healthy"
		}
	}

	fmt.Fprintf(command.App.Writer, "Runtime: %s\nAPI endpoint: %s\nHealth: %s\n", runtime.Docker, endpoint, health)
	return err
}
