// Copyright 2026 Infranet Technologies, PBC
// Author: Ashish Thakwani
// SPDX-License-Identifier: BUSL-1.1
// Change Date: Four years after first public distribution of this version under BUSL-1.1.
// Change License: MPL-2.0 (see LICENSE).

package ps

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/docker/docker/api/types"
	"github.com/docker/docker/api/types/filters"
	swarmtypes "github.com/docker/docker/api/types/swarm"
	"github.com/microstacks/shell/engine"
	stackruntime "github.com/microstacks/shell/runtime"
	"github.com/microstacks/stack/block"
	"github.com/microstacks/stack/vector"
	"github.com/urfave/cli"
)

var Cmd = cli.Command{
	Name:      "ps",
	Usage:     "List Vector Maps and running vectors",
	ArgsUsage: "[VECTOR]",
	Action:    action,
	Flags: []cli.Flag{
		cli.BoolFlag{Name: "recursive, r", Usage: "Display child vector paths recursively"},
	},
}

type node struct{ name, ip string }
type nodes map[string]node

type row struct {
	kind, image, node, nodeip, status, uptime, vector string
	target                                            string
}

func action(command *cli.Context) error {
	if command.NArg() > 1 {
		cli.ShowSubcommandHelp(command)
		return errors.New("invalid args")
	}
	notation := strings.TrimSpace(command.Args().First())
	target := stackruntime.Target{Endpoint: stackruntime.Local()}
	var err error
	if notation != "" {
		target, err = stackruntime.Resolve(notation)
		if err != nil {
			return err
		}
	}
	ctx := context.Background()
	rows, handled, err := mapped(ctx, target.Endpoint.URL(), target.Address(), command.Bool("recursive"), locate(ctx, target.Endpoint.URL()))
	if err != nil {
		return err
	}
	if notation != "" && !handled {
		return fmt.Errorf("vector target %s not found", notation)
	}
	print(rows)
	return nil
}

func mapped(ctx context.Context, endpoint, notation string, recurse bool, available nodes) ([]row, bool, error) {
	client, err := engine.Connect(endpoint)
	if err != nil {
		return nil, false, err
	}
	defer client.Close()
	maps, err := vector.List(ctx, client)
	if err != nil {
		return nil, false, err
	}
	handled := notation == ""
	var rows []row
	for _, mapping := range maps {
		if notation != "" && notation != mapping.Name && !strings.HasPrefix(notation, mapping.Name+"/") {
			continue
		}
		handled = true
		instances, err := mapping.Entries()
		if err != nil {
			return nil, true, err
		}
		paths := destinations(instances)
		for _, current := range instances {
			labels := current.Service.Spec.Labels
			address := vector.VectorAddress(current.Map, current.Path, current.Type, current.Index)
			if labels[block.LINK] != "" {
				address = path(current)
			}
			if !visible(notation, current.Map, address, recurse) {
				continue
			}
			item := row{kind: blockType(current.Type), vector: address}
			if current.Service.Spec.TaskTemplate.ContainerSpec != nil {
				item.image = current.Service.Spec.TaskTemplate.ContainerSpec.Image
			}
			if labels[block.LINK] != "" {
				item.target = paths[block.Target(labels)]
				item.status = "unbound"
				if item.target != "" {
					item.status = "linked"
				}
				item.uptime = formatUptime(current.Service.CreatedAt, time.Now())
			} else {
				status, nodeID, created, err := state(ctx, client, current.Service)
				if err != nil {
					return nil, true, err
				}
				item.status = status
				item.node, item.nodeip = available.name(nodeID), available.ip(nodeID)
				item.uptime = formatUptime(created, time.Now())
			}
			rows = append(rows, item)
		}
	}
	return rows, handled, nil
}

func destinations(instances []vector.Instance) map[string]string {
	paths := map[string]string{}
	for _, current := range instances {
		if current.Block != "" && current.Service.Spec.Labels[block.LINK] == "" {
			paths[current.Block] = path(current)
		}
	}
	return paths
}

func path(current vector.Instance) string {
	if current.Type == block.GATEWAY || current.Type == block.ROUTER {
		return current.Map
	}
	return current.Map + "/" + strings.TrimPrefix(current.Path, "/")
}

func state(ctx context.Context, client interface {
	TaskList(context.Context, types.TaskListOptions) ([]swarmtypes.Task, error)
}, service swarmtypes.Service) (string, string, time.Time, error) {
	status := "staged"
	created := service.Meta.CreatedAt
	filter := filters.NewArgs(filters.Arg("service", service.ID))
	tasks, err := client.TaskList(ctx, types.TaskListOptions{Filters: filter})
	if err != nil {
		return "", "", time.Time{}, err
	}
	for _, task := range tasks {
		if !active(task) {
			continue
		}
		return strings.ToLower(string(task.Status.State)), task.NodeID, task.Status.Timestamp, nil
	}
	return status, "", created, nil
}

func visible(notation, mapping, address string, recurse bool) bool {
	if notation == "" || notation == mapping {
		return recurse || address == mapping
	}
	if notation == address {
		return true
	}
	return recurse && strings.HasPrefix(address, strings.TrimRight(notation, "/")+"/")
}

func active(task swarmtypes.Task) bool {
	return task.DesiredState != swarmtypes.TaskStateShutdown && task.Status.State != swarmtypes.TaskStateShutdown && task.Status.State != swarmtypes.TaskStateComplete
}

func print(rows []row) { fmt.Print(render(rows)) }

func render(rows []row) string {
	rows = ordered(unique(rows))
	widths := map[string]int{"kind": 4, "image": 5, "node": 4, "nodeip": 6, "status": 6, "uptime": 6}
	for _, current := range rows {
		widths["kind"] = max(widths["kind"], len(current.kind))
		widths["image"] = max(widths["image"], len(current.image))
		widths["node"] = max(widths["node"], len(current.node))
		widths["nodeip"] = max(widths["nodeip"], len(current.nodeip))
		widths["status"] = max(widths["status"], len(current.status))
		widths["uptime"] = max(widths["uptime"], len(current.uptime))
	}
	format := fmt.Sprintf("%%-%ds  %%-%ds  %%-%ds  %%-%ds  %%-%ds  %%-%ds  %%s\n", widths["kind"], widths["image"], widths["node"], widths["nodeip"], widths["status"], widths["uptime"])
	var output strings.Builder
	fmt.Fprintf(&output, format, "TYPE", "IMAGE", "NODE", "NODEIP", "STATUS", "UPTIME", "VECTOR")
	for _, current := range rows {
		address := current.vector
		if current.target != "" {
			address += " -> " + current.target
		}
		fmt.Fprintf(&output, format, current.kind, current.image, current.node, current.nodeip, current.status, current.uptime, address)
	}
	return output.String()
}

func unique(rows []row) []row {
	seen := map[string]bool{}
	result := make([]row, 0, len(rows))
	for _, current := range rows {
		key := current.vector
		if !seen[key] {
			seen[key] = true
			result = append(result, current)
		}
	}
	return result
}

func ordered(rows []row) []row {
	result := append([]row(nil), rows...)
	sort.SliceStable(result, func(left, right int) bool { return vectorLess(result[left].vector, result[right].vector) })
	return result
}

func vectorLess(left, right string) bool {
	lhs, rhs := strings.Split(left, "/"), strings.Split(right, "/")
	for index := 0; index < min(len(lhs), len(rhs)); index++ {
		if lhs[index] == rhs[index] {
			continue
		}
		leftIndex, leftErr := strconv.Atoi(lhs[index])
		rightIndex, rightErr := strconv.Atoi(rhs[index])
		if leftErr == nil && rightErr == nil {
			return leftIndex < rightIndex
		}
		return lhs[index] < rhs[index]
	}
	return len(lhs) < len(rhs)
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

func formatUptime(created, now time.Time) string {
	if created.IsZero() {
		return ""
	}
	if now.Before(created) {
		return "0s"
	}
	elapsed := now.Sub(created).Truncate(time.Second)
	switch {
	case elapsed >= 24*time.Hour:
		return fmt.Sprintf("%dd", int(elapsed/(24*time.Hour)))
	case elapsed >= time.Hour:
		return fmt.Sprintf("%dh", int(elapsed/time.Hour))
	case elapsed >= time.Minute:
		return fmt.Sprintf("%dm", int(elapsed/time.Minute))
	default:
		return fmt.Sprintf("%ds", int(elapsed/time.Second))
	}
}

func locate(ctx context.Context, endpoint string) nodes {
	client, err := engine.Connect(endpoint)
	if err != nil {
		return nodes{}
	}
	defer client.Close()
	available, err := client.NodeList(ctx, types.NodeListOptions{})
	if err != nil {
		return nodes{}
	}
	result := nodes{}
	for _, current := range available {
		result[current.ID] = node{name: current.Description.Hostname, ip: current.Status.Addr}
	}
	return result
}

func (list nodes) name(id string) string {
	if current, found := list[id]; found {
		return current.name
	}
	return id
}

func (list nodes) ip(id string) string {
	if current, found := list[id]; found {
		return current.ip
	}
	return ""
}

func max(left, right int) int {
	if left > right {
		return left
	}
	return right
}
