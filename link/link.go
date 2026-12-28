// Copyright 2026 Infranet Technologies, PBC
// Author: Ashish Thakwani
// SPDX-License-Identifier: BUSL-1.1
// Change Date: Four years after first public distribution of this version under BUSL-1.1.
// Change License: MPL-2.0 (see LICENSE).

package link

import (
	"errors"
	"fmt"
	"path"
	"path/filepath"
	"strings"

	"github.com/microstacks/shell/cast"
	"github.com/microstacks/shell/source"
	"github.com/microstacks/stack/block"
	repository "github.com/microstacks/stack/hub"
	links "github.com/microstacks/stack/link"
	"github.com/urfave/cli"
)

var ErrSourceNotFound = errors.New("source block not found")

func Create(context *cli.Context, reference string, destination string, kind string) error {
	registry, err := repository.Connect(".")
	if err != nil {
		fmt.Printf("Unable to connect to hub: %v\n", err)
		return err
	}

	input, err := source.Parse(reference)
	if err != nil {
		return err
	}
	network, destinationPath := block.Parse(destination)
	stack, found := registry.Stacks[network]
	if !found {
		return fmt.Errorf("destination Block Stack %s not found", network)
	}

	var child block.Block
	domain := ""
	sourcePath := ""
	if input.Type == source.Local {
		sourcePath, err = relativeSource(input, stack.Location)
		domain = network
		if err == nil {
			child, err = registry.Resolve(domain + sourcePath)
		}
	} else if input.Type == source.Remote {
		child, err = registry.Lookup(input)
		domain = input.Name()
	} else {
		return fmt.Errorf("link source must be a relative block path such as ./%s/redis or a public HTTPS URL", network)
	}
	if err != nil {
		return fmt.Errorf("%w: %s: %v", ErrSourceNotFound, reference, err)
	}
	spec := child.Inspect()
	if kind == "" {
		kind = spec.Type
	}

	if kind != block.COMPONENT && kind != block.SERVICE {
		return fmt.Errorf("unsupported link kind: %s", kind)
	}

	if input.Type == source.Local && same(registry, destination, spec.Hash) {
		return self(child, kind)
	}

	target, err := registry.Gateway(network)
	if err != nil {
		fmt.Printf("Unable to get destination gateway: %v\n", err)
		return err
	}
	build := func(tag string) block.Block {
		base := block.New(
			spec.Image,
			block.Tag(tag),
			block.Kind(kind),
			block.Rank(rank(kind)),
			block.Scale(0),
		)
		base = contract(base, spec.Endpoints)
		if input.Type == source.Remote {
			base, _ = (block.Label{Key: source.Label, Value: reference}).Apply(base)
		}
		wrapped := cast.Block(base)
		return links.Block(wrapped, child)
	}

	var linked block.Block
	root, err := target.Root()
	if (destinationPath == "" || destinationPath == block.ROOT) && err != nil {
		linked, err = target.Root(build(spec.Name))
	} else if err != nil {
		fmt.Printf("Unable to get destination root: %v\n", err)
		return err
	} else {
		var parent block.Block
		var tag string
		if current, failure := root.Locate(destinationPath); failure == nil {
			parent = current
			tag = domain
			if sourcePath != "" {
				tag = spec.Name
			}
		} else {
			parent, err = root.Locate(path.Dir(destinationPath))
			tag = path.Base(destinationPath)
			if err != nil {
				fmt.Printf("Unable to get block at %s or its parent: %s\n", destination, err)
				return err
			}
		}
		linked, err = parent.Stack(build(tag))
	}

	if err != nil {
		fmt.Printf("Unable to link block: %v\n", err)
		return err
	}

	to, err := linked.Address()
	if err != nil {
		to = linked.Inspect().Path
	}
	from, err := child.Address()
	if err != nil {
		from = reference
	}
	fmt.Printf("Successfully linked %s to %s as %s\n", to, from, kind)
	return registry.Commit(network)
}

func contract(target block.Block, endpoints []block.Endpoint) block.Block {
	for _, endpoint := range endpoints {
		copy := block.Endpoint{Port: endpoint.Port, Protocol: endpoint.Protocol, Virtual: endpoint.Virtual}
		target, _ = copy.Apply(target)
	}
	return target
}

func relativeSource(input source.Source, root string) (string, error) {
	if input.Value != "." && input.Value != ".." &&
		!strings.HasPrefix(input.Value, "./") && !strings.HasPrefix(input.Value, "../") {
		return "", fmt.Errorf("links require a relative block path or a public HTTPS URL")
	}
	file, err := input.Location()
	if err != nil {
		return "", err
	}
	file, err = filepath.EvalSymlinks(file)
	if err != nil {
		return "", err
	}
	root, err = filepath.EvalSymlinks(root)
	if err != nil {
		return "", err
	}
	relative, err := filepath.Rel(root, file)
	if err != nil || relative == ".." || strings.HasPrefix(relative, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("links to other stacks require a public HTTPS URL")
	}
	if relative == ".stack" {
		return "", nil
	}
	if relative == "." {
		return block.ROOT, nil
	}
	return "/" + filepath.ToSlash(relative), nil
}

func same(registry *repository.Repository, destination string, hash string) bool {
	resolved, err := registry.Resolve(destination)
	if err != nil || resolved == nil {
		return false
	}
	return resolved.Inspect().Hash == hash
}

func self(child block.Block, kind string) error {
	config := child.Inspect()
	if len(config.Endpoints) == 0 {
		return fmt.Errorf("block %s has no endpoints to export", config.Path)
	}

	var updates []block.Modify
	for _, endpoint := range config.Endpoints {
		updates = append(updates, endpoint.Add(child))
	}

	updated, err := child.Update(updates...)
	if err != nil {
		return err
	}

	address, err := updated.Address()
	if err != nil {
		address = config.Path
	}
	fmt.Printf("Successfully linked %s to itself as %s\n", address, kind)
	return nil
}

func rank(kind string) uint64 {
	switch kind {
	case block.SERVICE:
		return 2
	default:
		return 1
	}
}
