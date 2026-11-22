// Copyright 2026 Infranet, PBC
// Author: Ashish Thakwani
// SPDX-License-Identifier: BUSL-1.1
// Change Date: Four years after first public distribution of this version under BUSL-1.1.
// Change License: MPL-2.0 (see LICENSE).

package upgrade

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
	Name:      "upgrade",
	Usage:     "Upgrade vectors to the current block specification",
	ArgsUsage: "VECTOR...",
	Action:    action,
}

func action(command *cli.Context) error {
	if len(command.Args()) == 0 {
		cli.ShowSubcommandHelp(command)
		return errors.New("invalid args")
	}
	ctx := context.Background()
	catalog := vector.Catalog{}
	var addresses []string
	for _, address := range command.Args() {
		target, err := stackruntime.Resolve(address)
		if err != nil {
			return err
		}
		addresses = append(addresses, target.Address())
	}
	endpoint := stackruntime.Local()
	client, err := vector.Client(endpoint.URL())
	if err != nil {
		return err
	}
	defer client.Close()
	for _, address := range addresses {
		mapping, _, _, err := vector.ParseTarget(ctx, client, address)
		if err != nil {
			return err
		}
		if _, found := catalog[mapping.Control]; found {
			continue
		}
		if mapping.Location == "" {
			return fmt.Errorf("vector map %s has no filesystem Block Stack location", mapping.Name)
		}
		stacks, err := repository.Read(mapping.Location, mapping.Control)
		if err != nil {
			return err
		}
		for name, source := range stacks {
			catalog[name] = vector.Stack{Location: source.Location, Blocks: source.Services}
		}
	}
	return vector.Upgrade(ctx, client, &catalog, addresses...)
}
