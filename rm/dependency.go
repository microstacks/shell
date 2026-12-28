// Copyright 2026 Infranet Technologies, PBC
// Author: Ashish Thakwani
// SPDX-License-Identifier: BUSL-1.1
// Change Date: Four years after first public distribution of this version under BUSL-1.1.
// Change License: MPL-2.0 (see LICENSE).

package rm

import (
	"fmt"
	"sort"
	"strings"

	"github.com/microstacks/shell/source"
	"github.com/microstacks/stack/block"
	repository "github.com/microstacks/stack/hub"
)

type graph map[string]map[string]bool

func topology(registry *repository.Repository) (graph, error) {
	domains := registry.Domains()
	gateways := map[string]block.Block{}
	targets := map[string]string{}
	for _, domain := range domains {
		gateway, err := registry.Gateway(domain)
		if err != nil {
			return nil, err
		}
		gateways[domain] = gateway.Block
		hash := gateway.Block.Inspect().Hash
		if hash != "" {
			targets[hash] = domain
		}
	}
	current := graph{}
	for domain := range gateways {
		root, err := registry.Resolve(domain + "/")
		if err != nil {
			if strings.Contains(err.Error(), "root block not found") {
				continue
			}
			return nil, err
		}
		err = walk(root, func(node block.Block) {
			if strings.HasPrefix(node.Inspect().Labels[source.Label], "https://") {
				return
			}
			target := block.Target(node.Inspect().Labels)
			dependency := targets[target]
			if dependency == "" {
				return
			}
			if current[domain] == nil {
				current[domain] = map[string]bool{}
			}
			current[domain][dependency] = true
		})
		if err != nil {
			return nil, err
		}
	}
	return current, nil
}

func (current graph) plan(root string, force ...bool) ([]string, error) {
	selected := map[string]bool{root: true}
	current.follow(root, selected)
	parents := current.parents(root, selected)
	if len(parents) > 0 && (len(force) == 0 || !force[0]) {
		return nil, fmt.Errorf("%s is referenced by %s", root, strings.Join(parents, ", "))
	}
	protected := map[string]bool{}
	for name := range selected {
		if name == root || len(current.parents(name, selected)) == 0 {
			continue
		}
		protected[name] = true
	}
	for name := range protected {
		current.protect(name, selected, protected)
	}
	var dependencies []string
	for name := range selected {
		if name != root && !protected[name] {
			dependencies = append(dependencies, name)
		}
	}
	sort.Strings(dependencies)
	return append([]string{root}, dependencies...), nil
}

func (current graph) follow(parent string, selected map[string]bool) {
	for child := range current[parent] {
		if selected[child] {
			continue
		}
		selected[child] = true
		current.follow(child, selected)
	}
}

func (current graph) protect(parent string, selected map[string]bool, protected map[string]bool) {
	for child := range current[parent] {
		if !selected[child] || protected[child] {
			continue
		}
		protected[child] = true
		current.protect(child, selected, protected)
	}
}

func (current graph) parents(child string, selected map[string]bool) []string {
	var parents []string
	for parent, children := range current {
		if selected[parent] || !children[child] {
			continue
		}
		parents = append(parents, parent)
	}
	sort.Strings(parents)
	return parents
}

func unlink(registry *repository.Repository, names ...string) error {
	for _, name := range names {
		root, err := registry.Resolve(name + "/")
		if err != nil {
			if strings.Contains(err.Error(), "root block not found") {
				continue
			}
			return err
		}
		if err := prune(registry, root); err != nil {
			return err
		}
	}
	return nil
}

func prune(registry *repository.Repository, current block.Block) error {
	if linked(current) {
		removed, err := Remove(current, true)
		if err != nil {
			return err
		}
		return registry.Delete(removed)
	}
	children, err := current.Children()
	if err != nil {
		return err
	}
	for _, child := range children {
		if err := prune(registry, child); err != nil {
			return err
		}
	}
	return nil
}

func walk(current block.Block, visit func(block.Block)) error {
	visit(current)
	children, err := current.Children()
	if err != nil {
		return err
	}
	for _, child := range children {
		if err := walk(child, visit); err != nil {
			return err
		}
	}
	return nil
}
