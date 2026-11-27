// Copyright 2026 Infranet Technologies, PBC
// Author: Ashish Thakwani
// SPDX-License-Identifier: BUSL-1.1
// Change Date: Four years after first public distribution of this version under BUSL-1.1.
// Change License: MPL-2.0 (see LICENSE).

package kill

import (
	"errors"
	"fmt"

	"github.com/microstacks/shell/discovery"
	"github.com/microstacks/stack/scheduler"
	"github.com/urfave/cli"
)

var Cmd = cli.Command{
	Name:      "kill",
	Usage:     "Remove a Vector Map or vector",
	ArgsUsage: "VECTOR-MAP|VECTOR-PATH|VECTOR",
	Action:    action,
	Flags: []cli.Flag{
		cli.BoolFlag{Name: "recursive, r", Usage: "Remove a Vector Map or vectors below a path"},
	},
}

func action(command *cli.Context) error {
	if command.NArg() != 1 {
		cli.ShowSubcommandHelp(command)
		return errors.New("invalid args: vector required")
	}
	target, err := discovery.Resolve(command.Args().First())
	if err != nil {
		return err
	}
	removed, err := scheduler.Kill(scheduler.Selection{
		Endpoint: target.Endpoint.URL(), Address: target.Address(), Recursive: command.Bool("recursive"),
	})
	if removed.Map != "" {
		fmt.Printf("Successfully removed Vector Map %s\n", removed.Map)
	}
	for _, address := range removed.Vectors {
		fmt.Printf("Successfully removed vector %s\n", address)
	}
	return err
}
