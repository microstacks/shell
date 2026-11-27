// Copyright 2026 Infranet Technologies, PBC
// Author: Ashish Thakwani
// SPDX-License-Identifier: BUSL-1.1
// Change Date: Four years after first public distribution of this version under BUSL-1.1.
// Change License: MPL-2.0 (see LICENSE).

package logs

import (
	"errors"
	"fmt"

	"github.com/microstacks/shell/discovery"
	"github.com/microstacks/stack/scheduler"
	"github.com/urfave/cli"
)

var Cmd = cli.Command{
	Name:      "logs",
	Usage:     "Show vector logs",
	ArgsUsage: "VECTOR-MAP|VECTOR-PATH|VECTOR",
	Action:    action,
	Flags: []cli.Flag{
		cli.BoolFlag{
			Name:  "recurse, r",
			Usage: "Show logs for child vector paths recursively",
		},
		cli.BoolFlag{
			Name:  "follow, f",
			Usage: "Follow log output",
		},
		cli.IntFlag{
			Name:  "tail, n",
			Usage: "Number of trailing lines to show",
			Value: 100,
		},
		cli.BoolFlag{
			Name:  "timestamps, t",
			Usage: "Show timestamps",
		},
	},
	Description: `Logs fetches output from a deployed vector map.

Use 'stack ps -r' to list vector maps, paths, and vectors.

Examples:
  stack logs example.com
  stack logs example.com/api
  stack logs example.com/api/1
  stack logs -r example.com
  stack logs -f example.com/api
  stack logs --timestamps example.com/api/1`,
}

func action(command *cli.Context) error {
	if len(command.Args()) != 1 {
		cli.ShowSubcommandHelp(command)
		return errors.New("invalid args: vector target required")
	}

	target, err := discovery.Resolve(command.Args().First())
	if err != nil {
		return err
	}
	return scheduler.Logs(scheduler.Stream{
		Selection:  scheduler.Selection{Endpoint: target.Endpoint.URL(), Address: target.Address(), Recursive: command.Bool("recurse")},
		Follow:     command.Bool("follow"),
		Tail:       command.Int("tail"),
		Timestamps: command.Bool("timestamps"),
		Output: func(line scheduler.Line) {
			if line.Label != "" {
				fmt.Fprintf(command.App.Writer, "[%s] ", line.Label)
			}
			fmt.Fprintln(command.App.Writer, line.Message)
		},
	})
}
