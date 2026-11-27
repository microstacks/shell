// Copyright 2026 Infranet Technologies, PBC
// Author: Ashish Thakwani
// SPDX-License-Identifier: BUSL-1.1
// Change Date: Four years after first public distribution of this version under BUSL-1.1.
// Change License: MPL-2.0 (see LICENSE).

package ps

import (
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/microstacks/shell/discovery"
	"github.com/microstacks/stack/block"
	"github.com/microstacks/stack/scheduler"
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
	target := discovery.Target{Endpoint: discovery.Local()}
	var err error
	if notation != "" {
		target, err = discovery.Resolve(notation)
		if err != nil {
			return err
		}
	}
	options := []scheduler.Listing{scheduler.Target(target.Address())}
	if command.Bool("recursive") {
		options = append(options, scheduler.Recursive())
	}
	records, matched, err := scheduler.Inventory(target.Endpoint.URL(), options...)
	if err != nil {
		return err
	}
	if notation != "" && !matched {
		return fmt.Errorf("vector target %s not found", notation)
	}
	now := time.Now()
	rows := make([]row, 0, len(records))
	for _, record := range records {
		rows = append(rows, row{
			kind: blockType(record.Kind), image: record.Image,
			node: record.Node, nodeip: record.IP, status: record.Status,
			uptime: formatUptime(record.Created, now), vector: record.Address, target: record.Target,
		})
	}
	fmt.Fprint(command.App.Writer, render(rows))
	return nil
}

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

func max(left, right int) int {
	if left > right {
		return left
	}
	return right
}
