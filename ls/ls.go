// Copyright 2026 Infranet Technologies, PBC
// Author: Ashish Thakwani
// SPDX-License-Identifier: BUSL-1.1
// Change Date: Four years after first public distribution of this version under BUSL-1.1.
// Change License: MPL-2.0 (see LICENSE).

package ls

import (
	"errors"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/microstacks/shell/source"
	"github.com/microstacks/stack/block"
	filesystem "github.com/microstacks/stack/hub"
	"github.com/urfave/cli"
)

var Cmd = cli.Command{
	Name:      "ls",
	Usage:     "List Block Stacks and blocks",
	ArgsUsage: "[STACK/PATH]",
	Action:    action,
	Flags: []cli.Flag{
		cli.BoolFlag{
			Name:  "recurse, r",
			Usage: "List child blocks recursively",
		},
	},
}

type row struct {
	kind    string
	image   string
	hash    string
	address string
	target  string
}

func describe(current block.Block, location string) row {
	spec := current.Inspect()
	target := ""
	if spec.Link != nil {
		target = reference(current, location)
	}
	return row{
		kind:    blockType(spec.Type),
		image:   spec.Image.String(),
		hash:    truncate(spec.Hash),
		address: address(current),
		target:  target,
	}
}

func reference(current block.Block, location string) string {
	spec := current.Inspect()
	if value := spec.Labels[source.Label]; value != "" {
		input, err := source.Parse(value)
		if err == nil {
			switch input.Type {
			case source.Local:
				resolved, err := input.Location(location)
				if err == nil {
					return filepath.Clean(resolved)
				}
			case source.Remote:
				return input.Value
			}
		}
	}
	return address(spec.Link)
}

func print(rows []row) {
	fmt.Print(render(rows))
}

func render(rows []row) string {
	widths := map[string]int{
		"kind":  len("TYPE"),
		"image": len("IMAGE"),
		"hash":  len("HASH"),
	}
	for _, row := range rows {
		widths["kind"] = max(widths["kind"], len(row.kind))
		widths["image"] = max(widths["image"], len(row.image))
		widths["hash"] = max(widths["hash"], len(row.hash))
	}

	format := fmt.Sprintf("%%-%ds  %%-%ds  %%-%ds  %%s\n", widths["kind"], widths["image"], widths["hash"])
	var output strings.Builder
	fmt.Fprintf(&output, format, "TYPE", "IMAGE", "HASH", "BLOCK")
	for _, row := range rows {
		location := row.address
		if row.target != "" {
			location += " -> " + row.target
		}
		fmt.Fprintf(&output, format, row.kind, row.image, row.hash, location)
	}
	return output.String()
}

func blockType(kind string) string {
	switch kind {
	case block.GATEWAY, block.ROUTER:
		return "ROUTER"
	case block.COMPONENT:
		return "COMPONENT"
	case block.SERVICE:
		return "SERVICE"
	default:
		return strings.ToUpper(kind)
	}
}

func address(current block.Block) string {
	spec := current.Inspect()
	if spec.Type == block.GATEWAY {
		value, err := current.Address()
		if err == nil && value != "" {
			return value
		}
	}

	domain := current.Domain()
	path := spec.Path
	if path == "" || path == block.ROOT {
		return domain + "/"
	}
	if strings.HasPrefix(path, "/") {
		return domain + path
	}
	return domain + "/" + path
}

func truncate(id string) string {
	if len(id) > 12 {
		return id[:12]
	}
	return id
}

func iterate(current block.Block, location string, recurse bool, rows *[]row) error {
	*rows = append(*rows, describe(current, location))
	if !recurse {
		return nil
	}
	children, err := current.Children()
	if err != nil {
		return err
	}
	for _, child := range children {
		if err := iterate(child, location, true, rows); err != nil {
			return err
		}
	}
	return nil
}

func tree(registry *filesystem.Repository, current block.Block, recurse bool, rows *[]row) error {
	stack, found := registry.Stacks[current.Domain()]
	if !found {
		return fmt.Errorf("block stack %s not found", current.Domain())
	}
	if err := iterate(current, stack.Location, recurse, rows); err != nil {
		return err
	}
	if !recurse || current.Inspect().Type != block.GATEWAY || current.Inspect().Labels[block.LINK] != "" {
		return nil
	}
	root, err := registry.Resolve(current.Domain() + "/")
	if err != nil {
		if strings.Contains(err.Error(), "root block not found") {
			return nil
		}
		return err
	}
	block.Dump(root)
	return iterate(root, stack.Location, true, rows)
}

func action(context *cli.Context) error {
	if len(context.Args()) > 1 {
		cli.ShowSubcommandHelp(context)
		return errors.New("invalid args")
	}

	recurse := context.Bool("recurse")
	notation := context.Args().Get(0)
	registry, err := filesystem.Connect(".")
	if err != nil {
		fmt.Printf("Unable to read Block Stacks: %v\n", err)
		return err
	}

	if notation == "" {
		list := registry.Domains()
		if len(list) == 0 {
			fmt.Println("No Block Stacks found. Run 'stack map IMAGE STACK' to create one.")
			return nil
		}
		if !recurse {
			for _, name := range list {
				fmt.Println(name)
			}
			return nil
		}

		var rows []row
		for _, name := range list {
			current, err := registry.Resolve(name)
			if err != nil {
				return err
			}
			if err := tree(registry, current, true, &rows); err != nil {
				return err
			}
		}
		print(rows)
		return nil
	}

	current, err := registry.Resolve(notation)
	if err != nil {
		fmt.Printf("Unable to find block: %v\n", err)
		return err
	}
	var rows []row
	if err := tree(registry, current, recurse, &rows); err != nil {
		return err
	}
	print(rows)
	return nil
}
