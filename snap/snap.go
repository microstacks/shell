// Copyright 2026 Infranet, PBC
// Author: Ashish Thakwani
// SPDX-License-Identifier: BUSL-1.1
// Change Date: Four years after first public distribution of this version under BUSL-1.1.
// Change License: MPL-2.0 (see LICENSE).

package snap

import (
	"context"
	"errors"

	stackruntime "github.com/microstacks/cli/runtime"
	"github.com/microstacks/stack/vector"
	"github.com/urfave/cli"
)

var Cmd = cli.Command{
	Name:      "snap",
	Usage:     "Place and start staged vectors on a node",
	ArgsUsage: "VECTOR",
	Flags: []cli.Flag{
		cli.BoolFlag{Name: "recursive, r", Usage: "Snap every staged vector in the vector map or path"},
	},
	Action: action,
}

func action(command *cli.Context) error {
	if len(command.Args()) != 1 {
		cli.ShowSubcommandHelp(command)
		return errors.New("invalid args")
	}
	target, err := stackruntime.Resolve(command.Args().First())
	if err != nil {
		return err
	}
	manager, err := vector.Client(target.Endpoint.URL())
	if err != nil {
		return err
	}
	defer manager.Close()
	return (vector.Placement{
		Context:   context.Background(),
		Manager:   manager,
		Address:   target.Address(),
		Recursive: command.Bool("recursive"),
	}).Snap()
}
