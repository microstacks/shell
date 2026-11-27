// Copyright 2026 Infranet Technologies, PBC
// Author: Ashish Thakwani
// SPDX-License-Identifier: BUSL-1.1
// Change Date: Four years after first public distribution of this version under BUSL-1.1.
// Change License: MPL-2.0 (see LICENSE).

package snap

import (
	"errors"
	"fmt"
	"net"
	"strings"

	"github.com/microstacks/shell/discovery"
	"github.com/microstacks/stack/scheduler"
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
	target, err := discovery.Resolve(command.Args().First())
	if err != nil {
		return err
	}
	return scheduler.Snap(scheduler.Selection{
		Endpoint:  target.Endpoint.URL(),
		Address:   target.Address(),
		Recursive: command.Bool("recursive"),
	}, scheduler.Node(node))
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
