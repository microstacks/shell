// Copyright 2026 Infranet Technologies, PBC
// Author: Ashish Thakwani
// SPDX-License-Identifier: BUSL-1.1
// Change Date: Four years after first public distribution of this version under BUSL-1.1.
// Change License: MPL-2.0 (see LICENSE).

package info

import (
	"fmt"

	"github.com/microstacks/shell/discovery"
	"github.com/microstacks/stack/scheduler"
	"github.com/urfave/cli"
)

var Cmd = cli.Command{
	Name:      "info",
	Usage:     "Show runtime, API endpoint, and health",
	ArgsUsage: " ",
	Flags:     []cli.Flag{cli.BoolFlag{Name: "prepare", Hidden: true}},
	Action:    action,
}

func action(command *cli.Context) error {
	if command.NArg() != 0 {
		return fmt.Errorf("stack info takes no arguments")
	}
	if command.Bool("prepare") {
		return scheduler.Prepare(discovery.Local().URL())
	}

	health, err := scheduler.Probe(discovery.Local().URL())
	fmt.Fprintf(command.App.Writer, "Runtime: %s\nAPI endpoint: %s\nHealth: %s\n", health.Runtime, health.Endpoint, health.Status)
	return err
}
