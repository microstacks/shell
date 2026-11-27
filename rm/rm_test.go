// Copyright 2026 Infranet Technologies, PBC
// Author: Ashish Thakwani
// SPDX-License-Identifier: BUSL-1.1
// Change Date: Four years after first public distribution of this version under BUSL-1.1.
// Change License: MPL-2.0 (see LICENSE).

package rm

import (
	"reflect"
	"testing"

	"github.com/microstacks/stack/block"
)

func TestRemoveLinkedParentRecursivelyRemovesLocalChildren(t *testing.T) {
	linked := linkedTree(t)

	if _, err := Remove(linked, true); err != nil {
		t.Fatalf("Remove(linked, true) returned error: %v", err)
	}
	children, err := linked.Children()
	if err != nil {
		t.Fatalf("linked.Children() returned error: %v", err)
	}
	if len(children) != 0 {
		t.Fatalf("linked parent has %d children after recursive removal, want 0", len(children))
	}
}

func TestRemoveLinkedParentRejectsNonRecursiveRemovalWithChildren(t *testing.T) {
	linked := linkedTree(t)

	if _, err := Remove(linked, false); err == nil {
		t.Fatal("Remove(linked, false) succeeded with a local child")
	}
	children, err := linked.Children()
	if err != nil {
		t.Fatalf("linked.Children() returned error: %v", err)
	}
	if len(children) != 1 {
		t.Fatalf("linked parent has %d children after rejected removal, want 1", len(children))
	}
}

func TestSameOrDescendant(t *testing.T) {
	cases := []struct {
		parent string
		child  string
		want   bool
	}{
		{"/", "/", true},
		{"/", "/redis/self", true},
		{"/redis", "/redis", true},
		{"/redis", "/redis/self", true},
		{"/redis", "/redisish", false},
		{"/redis", "/mysql", false},
	}

	for _, tc := range cases {
		if got := sameOrDescendant(tc.parent, tc.child); got != tc.want {
			t.Fatalf("sameOrDescendant(%q, %q) = %v, want %v", tc.parent, tc.child, got, tc.want)
		}
	}
}

func TestExternalLinksKeepsOnlyLinksOutsideRecursiveRemoval(t *testing.T) {
	target := block.New(
		block.Image{Name: "redis", Version: "latest"},
		block.Path("/redis"),
		block.Network("source"),
	)
	internal := block.New(
		block.Image{Name: "redis", Version: "latest"},
		block.Path("/redis/self"),
		block.Network("source"),
	)
	external := block.New(
		block.Image{Name: "redis", Version: "latest"},
		block.Path("/redis"),
		block.Network("target"),
	)

	scope := map[string]bool{
		identity(target):   true,
		identity(internal): true,
	}
	links := externalLinks(scope, []block.Block{internal, external})

	if len(links) != 1 {
		t.Fatalf("externalLinks() returned %d links, want 1", len(links))
	}
	if got := links[0].Inspect().Network; got != "target" {
		t.Fatalf("externalLinks()[0].Network = %q, want target", got)
	}
}

func TestExternalLinksIgnoresSelfLinkInSameGateway(t *testing.T) {
	target := block.New(
		block.Image{Name: "redis", Version: "latest"},
		block.Path("/redis"),
		block.Hash("redis"),
		block.Network("source"),
	)
	internal := block.New(
		block.Image{Name: "redis", Version: "latest"},
		block.Path("/redis/redis"),
		block.Hash("self-link"),
		block.Network("source"),
	)
	external := block.New(
		block.Image{Name: "redis", Version: "latest"},
		block.Path("/redis/redis"),
		block.Hash("external-link"),
		block.Network("consumer"),
		block.Bridge("source"),
	)

	scope := map[string]bool{
		identity(target):   true,
		identity(internal): true,
	}
	links := externalLinks(scope, []block.Block{internal, external})

	if len(links) != 1 {
		t.Fatalf("externalLinks() returned %d links, want 1", len(links))
	}
	if got := links[0].Inspect().Hash; got != "external-link" {
		t.Fatalf("externalLinks()[0].Hash = %q, want external-link", got)
	}
}

func TestOrderRemovesConsumerBeforeLinkedSource(t *testing.T) {
	root, err := linkedGraph()
	if err != nil {
		t.Fatal(err)
	}

	children, err := children(root, true)
	if err != nil {
		t.Fatal(err)
	}
	if len(children) != 2 {
		t.Fatalf("children length = %d, want 2", len(children))
	}
	if got := location(children[0]); got != "/admin" {
		t.Fatalf("children[0] = %q, want /admin", got)
	}
	if got := location(children[1]); got != "/mongo" {
		t.Fatalf("children[1] = %q, want /mongo", got)
	}
}

func TestRecursiveRemoveAllowsCrossBranchLinksInsideTree(t *testing.T) {
	root, err := crossBranchLinkGraph()
	if err != nil {
		t.Fatal(err)
	}

	if _, err := Remove(root, true); err != nil {
		t.Fatalf("Remove(root, true) returned error: %v", err)
	}
	children, err := root.Children()
	if err != nil {
		t.Fatal(err)
	}
	if len(children) != 0 {
		t.Fatalf("root children = %d, want 0", len(children))
	}
}

func TestFollowKeepsSharedBlockDependency(t *testing.T) {
	current := graph{
		"first":  {"mysql": true},
		"second": {"mysql": true},
	}
	names, err := current.plan("first")
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(names, []string{"first"}) {
		t.Fatalf("plan = %#v, want first only", names)
	}
}

func TestFollowRemovesLastBlockDependency(t *testing.T) {
	current := graph{"wordpress": {"mysql": true}}
	names, err := current.plan("wordpress")
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(names, []string{"wordpress", "mysql"}) {
		t.Fatalf("plan = %#v, want wordpress and mysql", names)
	}
}

func TestFollowRemovesUnreferencedBlockCycle(t *testing.T) {
	current := graph{
		"root":  {"left": true},
		"left":  {"right": true},
		"right": {"left": true},
	}
	names, err := current.plan("root")
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(names, []string{"root", "left", "right"}) {
		t.Fatalf("plan = %#v, want root, left, and right", names)
	}
}

func TestFollowKeepsReferencedBlockCycle(t *testing.T) {
	current := graph{
		"root":    {"left": true},
		"outside": {"left": true},
		"left":    {"right": true},
		"right":   {"left": true},
	}
	names, err := current.plan("root")
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(names, []string{"root"}) {
		t.Fatalf("plan = %#v, want root only", names)
	}
}

func linkedTree(t *testing.T) block.Block {
	t.Helper()

	source := block.New(
		block.Image{Name: "source", Version: "latest"},
		block.Path("/"),
		block.Hash("source"),
		block.Rank(1),
	)
	linked := block.New(
		block.Image{Name: "linked", Version: "latest"},
		block.Path("/"),
		block.Hash("linked"),
		block.Rank(1),
	)
	var err error
	linked, err = block.Link{Block: source}.Apply(linked)
	if err != nil {
		t.Fatalf("link root: %v", err)
	}
	child := block.New(
		block.Image{Name: "child", Version: "latest"},
		block.Tag("api"),
		block.Hash("child"),
		block.Rank(2),
	)
	if _, err := linked.Stack(child); err != nil {
		t.Fatalf("stack child: %v", err)
	}

	return linked
}

func linkedGraph() (block.Block, error) {
	root := block.New(
		block.Image{Name: "root", Version: "latest"},
		block.Path("/"),
		block.Hash("root"),
		block.Rank(1),
	)
	mongo := block.New(
		block.Image{Name: "mongo", Version: "latest"},
		block.Tag("mongo"),
		block.Hash("mongo"),
		block.Rank(2),
	)
	admin := block.New(
		block.Image{Name: "admin", Version: "latest"},
		block.Tag("admin"),
		block.Hash("admin"),
		block.Rank(2),
	)

	var err error
	mongo, err = root.Stack(mongo)
	if err != nil {
		return nil, err
	}
	admin, err = root.Stack(admin)
	if err != nil {
		return nil, err
	}

	dependency := block.New(
		block.Image{Name: "mongo", Version: "latest"},
		block.Tag("mongo"),
		block.Hash("admin-link"),
		block.Rank(3),
	)
	dependency, err = dependency.Update(block.Label{Key: block.LINK, Value: mongo.Inspect().Hash}.Add())
	if err != nil {
		return nil, err
	}
	if _, err := admin.Stack(dependency); err != nil {
		return nil, err
	}

	return root, nil
}

func crossBranchLinkGraph() (block.Block, error) {
	root := block.New(
		block.Image{Name: "root", Version: "latest"},
		block.Path("/"),
		block.Hash("root"),
		block.Network("cluster"),
		block.Rank(1),
	)
	query := block.New(
		block.Image{Name: "mongo", Version: "latest"},
		block.Tag("query"),
		block.Hash("query"),
		block.Rank(2),
	)
	config := block.New(
		block.Image{Name: "mongo", Version: "latest"},
		block.Tag("config"),
		block.Hash("config"),
		block.Rank(3),
	)
	shard := block.New(
		block.Image{Name: "mongo", Version: "latest"},
		block.Tag("shard"),
		block.Hash("shard"),
		block.Rank(3),
	)

	var err error
	query, err = root.Stack(query)
	if err != nil {
		return nil, err
	}
	config, err = query.Stack(config)
	if err != nil {
		return nil, err
	}
	shard, err = query.Stack(shard)
	if err != nil {
		return nil, err
	}

	dependency := block.New(
		block.Image{Name: "mongo", Version: "latest"},
		block.Tag("config"),
		block.Hash("shard-config-link"),
		block.Rank(4),
	)
	dependency, err = dependency.Update(block.Label{Key: block.LINK, Value: config.Inspect().Hash}.Add())
	if err != nil {
		return nil, err
	}
	if _, err := shard.Stack(dependency); err != nil {
		return nil, err
	}

	return root, nil
}
