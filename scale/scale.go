// Copyright 2026 Infranet, PBC
// Author: Ashish Thakwani
// SPDX-License-Identifier: BUSL-1.1
// Change Date: Four years after first public distribution of this version under BUSL-1.1.
// Change License: MPL-2.0 (see LICENSE).

package scale

import (
	"context"
	"errors"
	"fmt"

	stackruntime "github.com/microstacks/cli/runtime"
	repository "github.com/microstacks/stack/hub"
	"github.com/microstacks/stack/vector"
	"github.com/urfave/cli"
)

var Cmd = cli.Command{
	Name:      "scale",
	Usage:     "Add one staged vector to an existing vector path",
	ArgsUsage: "VECTOR-PATH",
	Action:    action,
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
	client, err := vector.Client(target.Endpoint.URL())
	if err != nil {
		return err
	}
	defer client.Close()
	ctx := context.Background()
	mapping, _, _, err := vector.ParseTarget(ctx, client, target.Address())
	if err != nil {
		return err
	}
	if mapping.Location == "" {
		return fmt.Errorf("vector map %s has no filesystem Block Stack location", mapping.Name)
	}
	stacks, err := repository.Read(mapping.Location, mapping.Control)
	if err != nil {
		return err
	}
	source := stacks[mapping.Control]
	return vector.Scale(ctx, client, target.Address(), source.Services...)
}
