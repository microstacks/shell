// Copyright 2026 Infranet Technologies, PBC
// Author: Ashish Thakwani
// SPDX-License-Identifier: BUSL-1.1
// Change Date: Four years after first public distribution of this version under BUSL-1.1.
// Change License: MPL-2.0 (see LICENSE).

package upgrade

import (
	"errors"
	"fmt"

	stackruntime "github.com/microstacks/shell/runtime"
	repository "github.com/microstacks/stack/hub"
	runtime "github.com/microstacks/stack/runtime"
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
	targets := make([]stackruntime.Target, 0, len(command.Args()))
	for _, address := range command.Args() {
		target, err := stackruntime.Resolve(address)
		if err != nil {
			return err
		}
		targets = append(targets, target)
	}
	endpoint := stackruntime.Local()
	engine, err := runtime.Connect(endpoint.URL())
	if err != nil {
		return err
	}
	defer engine.Close()
	maps, err := engine.Maps()
	if err != nil {
		return err
	}
	for _, target := range targets {
		mapping, err := maps.Find(target.Map)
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
		source, found := stacks[mapping.Control]
		if !found {
			return fmt.Errorf("block stack %s not found at %s", mapping.Control, mapping.Location)
		}
		if err := engine.Upgrade(target.Address(), source); err != nil {
			return err
		}
	}
	return nil
}
