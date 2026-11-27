// Copyright 2026 Infranet Technologies, PBC
// Author: Ashish Thakwani
// SPDX-License-Identifier: BUSL-1.1
// Change Date: Four years after first public distribution of this version under BUSL-1.1.
// Change License: MPL-2.0 (see LICENSE).

package kill

import (
	"context"
	"errors"
	"fmt"
	"strings"

	dockerclient "github.com/docker/docker/client"
	stackruntime "github.com/microstacks/shell/runtime"
	"github.com/microstacks/stack/block"
	"github.com/microstacks/stack/vector"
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

type selection struct {
	address string
	mapping vector.Map
	path    string
	index   int
	recurse bool
}

func action(command *cli.Context) error {
	if command.NArg() != 1 {
		cli.ShowSubcommandHelp(command)
		return errors.New("invalid args: vector required")
	}
	target, err := stackruntime.Resolve(command.Args().First())
	if err != nil {
		return err
	}
	ctx := context.Background()
	client, err := vector.Client(target.Endpoint.URL())
	if err != nil {
		return err
	}
	defer client.Close()
	maps, err := vector.List(ctx, client)
	if err != nil {
		return err
	}
	mapping, err := maps.Find(target.Map)
	if err != nil {
		return err
	}
	if target.Path == "" && command.Bool("recursive") {
		if _, err := vector.RemoveMap(ctx, client, mapping.Name); err != nil {
			return err
		}
		fmt.Printf("Successfully removed Vector Map %s\n", mapping.Name)
		return nil
	}
	_, path, slot, err := vector.ParseTarget(ctx, client, target.Address())
	if err != nil {
		return err
	}
	vectors, err := mapping.List()
	if err != nil {
		return err
	}
	selected, err := (selection{address: target.Address(), mapping: mapping, path: path, index: slot, recurse: command.Bool("recursive")}).vectors(vectors)
	if err != nil {
		return err
	}
	for _, current := range selected {
		address := vector.VectorAddress(current.Map, current.Path, current.Type, current.Index)
		if err := client.ServiceRemove(ctx, current.Service.ID); err != nil && !dockerclient.IsErrNotFound(err) {
			return fmt.Errorf("remove vector %s: %w", address, err)
		}
		fmt.Printf("Successfully removed vector %s\n", address)
	}
	return nil
}

func (current selection) vectors(vectors []vector.Instance) ([]vector.Instance, error) {
	if current.address == current.mapping.Name {
		if current.recurse {
			return vectors, nil
		}
		for _, item := range vectors {
			if item.Type == block.GATEWAY || item.Type == block.ROUTER {
				return []vector.Instance{item}, nil
			}
		}
		return nil, fmt.Errorf("router vector %s not found", current.address)
	}
	if current.index > 0 {
		item, err := vector.FindVector(vectors, current.path, current.index)
		if err != nil {
			return nil, err
		}
		return []vector.Instance{item}, nil
	}
	if !current.recurse {
		return nil, fmt.Errorf("kill expects one vector; use --recursive for vector path %s", current.address)
	}
	var selected []vector.Instance
	for _, item := range vectors {
		if item.Type == block.GATEWAY || item.Type == block.ROUTER {
			continue
		}
		if item.Path == current.path || within(item.Path, current.path) {
			selected = append(selected, item)
		}
	}
	if len(selected) == 0 {
		return nil, fmt.Errorf("no vectors match %s", current.address)
	}
	return selected, nil
}

func within(source, target string) bool {
	return target == "/" || strings.HasPrefix(source, strings.TrimRight(target, "/")+"/")
}
