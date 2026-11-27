// Copyright 2026 Infranet Technologies, PBC
// Author: Ashish Thakwani
// SPDX-License-Identifier: BUSL-1.1
// Change Date: Four years after first public distribution of this version under BUSL-1.1.
// Change License: MPL-2.0 (see LICENSE).

package scale

import (
	"errors"
	"fmt"

	stackruntime "github.com/microstacks/shell/runtime"
	repository "github.com/microstacks/stack/hub"
	runtime "github.com/microstacks/stack/runtime"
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
	engine, err := runtime.Connect(target.Endpoint.URL())
	if err != nil {
		return err
	}
	defer engine.Close()
	maps, err := engine.Maps()
	if err != nil {
		return err
	}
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
	return engine.Scale(target.Address(), source)
}
