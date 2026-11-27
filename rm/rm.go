// Copyright 2026 Infranet Technologies, PBC
// Author: Ashish Thakwani
// SPDX-License-Identifier: BUSL-1.1
// Change Date: Four years after first public distribution of this version under BUSL-1.1.
// Change License: MPL-2.0 (see LICENSE).

package rm

import (
	"errors"
	"fmt"
	"os"
	"sort"
	"strings"

	"github.com/microstacks/stack/block"
	repository "github.com/microstacks/stack/hub"
	"github.com/urfave/cli"
)

var Cmd = cli.Command{
	Name:      "rm",
	Usage:     "Remove a Block Stack or block",
	ArgsUsage: "TARGET",
	Action:    action,
	Flags: []cli.Flag{
		cli.BoolFlag{Name: "recurse, r", Usage: "Remove child blocks recursively"},
		cli.BoolFlag{
			Name:  "links, l",
			Usage: "Remove unreferenced dependency Block Stacks",
		},
	},
}

type request struct {
	registry *repository.Repository
	current  block.Block
	recurse  bool
	links    bool
}

// Remove checks that target has no inbound links, then deletes it.
// When recurse is true it walks the subtree depth-first: each child is checked
// and deleted before the parent, so link blocks are naturally gone before the
// main block they referenced is removed.
// Link blocks are deleted without resolving their targets, since a link is just
// a pointer to a block in another domain. A linked block can still own local
// children, though, so recursive removal must walk those children first. We
// detect links via the LINK label rather than spec.Link because spec.Link is
// only populated after a successful links() call, which may fail for
// unresolvable cross-domain references.
func Remove(target block.Block, recurse bool) (block.Block, error) {
	scope := map[string]bool{}
	if recurse {
		scope = deletionScope(target)
	}
	return remove(target, recurse, scope)
}

func remove(target block.Block, recurse bool, scope map[string]bool) (block.Block, error) {
	if target.Inspect().Labels[block.LINK] != "" {
		children, err := children(target, false)
		if err != nil {
			return nil, fmt.Errorf("failed to check linked block children: %w", err)
		}
		if len(children) > 0 && !recurse {
			return nil, fmt.Errorf("cannot remove linked block with children")
		}
		for _, child := range children {
			if _, err := remove(child, true, scope); err != nil {
				return nil, err
			}
		}

		// Remove the local link entry without following its target.
		return target.Remove()
	}

	linked, err := target.Links()
	if err != nil {
		return nil, err
	}
	if recurse {
		linked = externalLinks(scope, linked)
	}
	for _, l := range linked {
		address, _ := l.Address()
		fmt.Fprintf(os.Stderr, "Cannot remove: %s is linked by %s\n", target.Inspect().Path, address)
	}
	if len(linked) > 0 {
		return nil, fmt.Errorf("block has active links; remove them first")
	}

	if recurse {
		children, _ := children(target, true)
		for _, child := range children {
			if _, err := remove(child, recurse, scope); err != nil {
				return nil, err
			}
		}
	}

	return target.Remove()
}

func deletionScope(target block.Block) map[string]bool {
	scope := map[string]bool{}
	var walk func(block.Block)
	walk = func(current block.Block) {
		scope[identity(current)] = true
		children, _ := current.Children()
		for _, child := range children {
			walk(child)
		}
	}
	walk(target)
	return scope
}

func externalLinks(scope map[string]bool, linked []block.Block) []block.Block {
	var external []block.Block
	for _, l := range linked {
		if scope[identity(l)] {
			continue
		}
		external = append(external, l)
	}
	return external
}

func identity(current block.Block) string {
	spec := current.Inspect()
	if spec.Hash != "" {
		return spec.Hash
	}
	return spec.Network + ":" + location(current)
}

func sameOrDescendant(parent string, child string) bool {
	parent = strings.TrimRight(parent, "/")
	child = strings.TrimRight(child, "/")
	if parent == "" {
		parent = "/"
	}
	if child == "" {
		child = "/"
	}
	if parent == "/" {
		return strings.HasPrefix(child, "/")
	}
	return child == parent || strings.HasPrefix(child, parent+"/")
}

func action(context *cli.Context) error {
	recurse := context.Bool("recurse")
	links := context.Bool("links")
	name := context.Args().Get(0)
	if context.NArg() != 1 {
		cli.ShowSubcommandHelp(context)
		return errors.New("invalid args: Block Stack or block required")
	}
	if links && !recurse {
		return fmt.Errorf("--links requires --recurse")
	}
	if strings.Contains(name, "://") {
		return fmt.Errorf("rm only removes filesystem Block Stacks and blocks; use stack kill for Vector Maps")
	}
	registry, err := repository.Connect(".")
	if err != nil {
		fmt.Printf("Unable to read Block Stacks: %v\n", err)
		return err
	}

	current, err := resolve(registry, name)
	if err != nil {
		return err
	}
	if current.Inspect().Type == block.GATEWAY {
		return domains(request{registry: registry, current: current, recurse: recurse, links: links})
	}
	if links {
		return fmt.Errorf("--links only applies to Block Stacks")
	}
	block.Dump(current.Inspect().Gateway)
	removed, err := Remove(current, recurse)
	if err != nil {
		fmt.Printf("Failed to remove: %s, %s\n", name, err)
		return err
	}
	if err := registry.Delete(removed); err != nil {
		return err
	}
	address, err := current.Address()
	if err != nil {
		address = name
	}
	fmt.Printf("Successfully removed %s\n", address)
	return nil
}

func domains(removal request) error {
	names := []string{removal.current.Domain()}
	graph, err := topology(removal.registry)
	if err != nil {
		return err
	}
	if removal.links {
		names, err = graph.plan(removal.current.Domain())
		if err != nil {
			return err
		}
	} else {
		parents := graph.parents(removal.current.Domain(), map[string]bool{removal.current.Domain(): true})
		if len(parents) > 0 {
			return fmt.Errorf("block stack %s is referenced by %s", removal.current.Domain(), strings.Join(parents, ", "))
		}
	}
	if removal.links {
		if err := unlink(removal.registry, names...); err != nil {
			return err
		}
	}
	for _, name := range names {
		gateway, err := removal.registry.Gateway(name)
		if err != nil {
			return err
		}
		if err := removeDomain(removal.registry, gateway.Block, removal.recurse); err != nil {
			fmt.Printf("Failed to remove: %s, %s\n", name, err)
			return err
		}
		fmt.Printf("Successfully removed %s\n", name)
	}
	return nil
}

func resolve(registry *repository.Repository, notation string) (block.Block, error) {
	if !strings.Contains(notation, "/") {
		gateway, err := registry.Gateway(notation)
		if err != nil {
			return nil, err
		}
		return gateway.Block, nil
	}
	return registry.Resolve(notation)
}

func removeDomain(registry *repository.Repository, current block.Block, recurse bool) error {
	if current.Inspect().Labels[block.LINK] != "" {
		removed, err := Remove(current, false)
		if err != nil {
			return err
		}
		if err := registry.Delete(removed); err != nil {
			return err
		}
		return nil
	}

	root, err := registry.Resolve(current.Domain() + "/")
	if err != nil && !strings.Contains(err.Error(), "root block not found") {
		return err
	}
	if root != nil {
		if !recurse {
			return fmt.Errorf("domain has a root block; use 'stack rm -r %s' to remove the gateway and block tree", current.Domain())
		}
		if _, err := Remove(root, true); err != nil {
			return err
		}
	}
	removed, err := Remove(current, false)
	if err != nil {
		return err
	}
	if err := registry.Delete(removed); err != nil {
		return err
	}
	return nil
}

func children(parent block.Block, reverse bool) ([]block.Block, error) {
	children, err := parent.Children()
	if err != nil {
		return nil, err
	}
	return order(children, reverse), nil
}

func order(children []block.Block, reverse bool) []block.Block {
	blocks := append([]block.Block(nil), children...)
	sort.SliceStable(blocks, func(left int, right int) bool {
		return less(blocks[left], blocks[right])
	})
	paths := map[string]block.Block{}
	hashes := map[string]string{}
	for _, child := range blocks {
		if !linked(child) {
			path := location(child)
			paths[path] = child
			if hash := child.Inspect().Hash; hash != "" {
				hashes[hash] = path
			}
		}
	}

	var ordered []block.Block
	for len(blocks) > 0 {
		index := -1
		for current, child := range blocks {
			if linked(child) || ready(child, paths, hashes, ordered, blocks, reverse) {
				index = current
				break
			}
		}
		if index < 0 {
			ordered = append(ordered, blocks...)
			break
		}
		ordered = append(ordered, blocks[index])
		blocks = append(blocks[:index], blocks[index+1:]...)
	}
	return ordered
}

func ready(child block.Block, paths map[string]block.Block, hashes map[string]string, ordered []block.Block, blocks []block.Block, reverse bool) bool {
	seen := map[string]bool{}
	for _, current := range ordered {
		seen[location(current)] = true
	}
	if reverse {
		path := location(child)
		for _, current := range blocks {
			if location(current) == path {
				continue
			}
			if refs(current, paths, hashes)[path] {
				return false
			}
		}
		return true
	}
	for path := range refs(child, paths, hashes) {
		if path == location(child) {
			continue
		}
		if !seen[path] {
			return false
		}
	}
	return true
}

func refs(parent block.Block, paths map[string]block.Block, hashes map[string]string) map[string]bool {
	found := map[string]bool{}
	var walk func(block.Block)
	walk = func(current block.Block) {
		target := targetPath(current, hashes)
		for path := range paths {
			if target != "" && sameOrDescendant(path, target) {
				found[path] = true
			}
		}
		children, _ := current.Children()
		for _, child := range children {
			walk(child)
		}
	}
	walk(parent)
	return found
}

func targetPath(current block.Block, hashes map[string]string) string {
	spec := current.Inspect()
	if spec.Link != nil {
		return location(spec.Link)
	}
	target := block.Target(spec.Labels)
	if target == "" {
		return ""
	}
	if path := hashes[target]; path != "" {
		return path
	}
	return canonical(target)
}

func linked(current block.Block) bool {
	spec := current.Inspect()
	return spec.Link != nil || block.Target(spec.Labels) != ""
}

func less(left block.Block, right block.Block) bool {
	a := left.Inspect()
	b := right.Inspect()
	if linked(left) != linked(right) {
		return linked(left)
	}
	if a.Rank != b.Rank {
		return a.Rank < b.Rank
	}
	return location(left) < location(right)
}

func location(current block.Block) string {
	path := strings.TrimRight(current.Inspect().Path, "/")
	if path == "" {
		return "/"
	}
	return path
}

func canonical(path string) string {
	path = strings.TrimRight(path, "/")
	if path == "" {
		return ""
	}
	if !strings.HasPrefix(path, "/") {
		path = "/" + path
	}
	return path
}
