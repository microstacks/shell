// Copyright 2026 Infranet Technologies, PBC
// Author: Ashish Thakwani
// SPDX-License-Identifier: BUSL-1.1
// Change Date: Four years after first public distribution of this version under BUSL-1.1.
// Change License: MPL-2.0 (see LICENSE).

package inspect

import (
	"encoding/json"
	"errors"
	"fmt"

	"github.com/microstacks/shell/target"
	"github.com/microstacks/stack/block"
	repository "github.com/microstacks/stack/hub"
	"github.com/urfave/cli"
)

var Cmd = cli.Command{
	Name:      "inspect",
	Usage:     "Inspect a block specification",
	ArgsUsage: "TARGET",
	Action:    action,
}

func action(context *cli.Context) error {
	if len(context.Args()) == 0 {
		cli.ShowSubcommandHelp(context)
		return errors.New("Invalid args!")
	}

	notation := context.Args().Get(0)

	hub, err := repository.Connect(".")
	if err != nil {
		fmt.Printf("Unable to connect to hub: %v\n", err)
		return err
	}

	current, err := target.Resolve(hub, notation)
	if err != nil {
		fmt.Printf("Unable to find target: %v\n", err)
		return err
	}

	output, err := json.MarshalIndent(view(current), "", "    ")
	if err != nil {
		fmt.Println(err)
		return err
	}

	fmt.Println(string(output))

	return nil
}

func view(target block.Block) map[string]interface{} {
	spec := target.Inspect()

	result := map[string]interface{}{
		"type":      spec.Type,
		"name":      spec.Name,
		"path":      spec.Path,
		"hash":      spec.Hash,
		"network":   spec.Network,
		"image":     spec.Image,
		"replicas":  spec.Replicas,
		"envs":      spec.Envs,
		"volumes":   spec.Volumes,
		"endpoints": spec.Endpoints,
		"labels":    spec.Labels,
		"command":   spec.Command,
		"args":      spec.Args,
	}
	if len(spec.ContainerLabels) > 0 {
		result["containerLabels"] = spec.ContainerLabels
	}

	if spec.Link != nil {
		result["link"] = spec.Link.Inspect().Path
	}

	return result
}
