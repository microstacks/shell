// Copyright 2026 Infranet Technologies, PBC
// Author: Ashish Thakwani
// SPDX-License-Identifier: BUSL-1.1
// Change Date: Four years after first public distribution of this version under BUSL-1.1.
// Change License: MPL-2.0 (see LICENSE).

package snap

import (
	"context"
	"errors"
	"fmt"
	"net"
	"strings"

	stackruntime "github.com/microstacks/shell/runtime"
	"github.com/microstacks/stack/vector"
	"github.com/urfave/cli"
)

var Cmd = cli.Command{
	Name:      "snap",
	Usage:     "Place and start staged vectors on a node",
	ArgsUsage: "VECTOR [NODE]",
	Flags: []cli.Flag{
		cli.BoolFlag{Name: "recursive, r", Usage: "Snap every staged vector in the vector map or path"},
	},
	Action: action,
}

func action(command *cli.Context) error {
	if len(command.Args()) < 1 || len(command.Args()) > 2 {
		cli.ShowSubcommandHelp(command)
		return errors.New("invalid args")
	}
	node, err := selector(command.Args().Get(1))
	if err != nil {
		return err
	}
	target, err := stackruntime.Resolve(command.Args().First())
	if err != nil {
		return err
	}
	manager, err := vector.Client(target.Endpoint.URL())
	if err != nil {
		return err
	}
	defer manager.Close()
	return (vector.Placement{
		Context:   context.Background(),
		Manager:   manager,
		Address:   target.Address(),
		Node:      node,
		Recursive: command.Bool("recursive"),
	}).Snap()
}

func selector(value string) (string, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return "", nil
	}
	if strings.Contains(value, "://") || strings.ContainsAny(value, "/@ ") {
		return "", fmt.Errorf("invalid Swarm node %q", value)
	}
	if strings.Contains(value, ":") {
		address := net.ParseIP(strings.Trim(value, "[]"))
		if address == nil {
			return "", fmt.Errorf("invalid Swarm node %q", value)
		}
		return address.String(), nil
	}
	return value, nil
}
