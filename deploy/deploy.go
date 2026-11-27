// Copyright 2026 Infranet Technologies, PBC
// Author: Ashish Thakwani
// SPDX-License-Identifier: BUSL-1.1
// Change Date: Four years after first public distribution of this version under BUSL-1.1.
// Change License: MPL-2.0 (see LICENSE).

package deploy

import (
	"errors"
	"fmt"
	"net"
	"path/filepath"
	"strings"

	discovery "github.com/microstacks/shell/runtime"
	repository "github.com/microstacks/stack/hub"
	stackruntime "github.com/microstacks/stack/runtime"
	"github.com/urfave/cli"
)

var Cmd = cli.Command{
	Name:      "deploy",
	Usage:     "Deploy a Block Stack as a Vector Map",
	ArgsUsage: "BLOCK-STACK [DOMAIN]",
	Flags: []cli.Flag{
		cli.BoolFlag{Name: "stage", Usage: "Create vectors without snapping them to a node"},
		cli.StringFlag{Name: "stack", Usage: "Filesystem Block Stack directory"},
	},
	Action: action,
}

func action(command *cli.Context) error {
	request, err := parse(command.Args())
	if err != nil {
		cli.ShowSubcommandHelp(command)
		return err
	}
	directory := strings.TrimSpace(command.String("stack"))
	if directory == "" {
		directory = request.control
	}
	directory, err = filepath.Abs(directory)
	if err != nil {
		return err
	}
	if request.name == "" {
		request.name, err = discovery.Domain(request.control)
		if err != nil {
			return err
		}
	}
	loaded, err := repository.Read(directory, request.control)
	if err != nil {
		return err
	}
	source, found := loaded[request.control]
	if !found {
		return fmt.Errorf("block stack %s not found", request.control)
	}
	endpoint := discovery.Local()
	runtime, err := stackruntime.Connect(endpoint.URL())
	if err != nil {
		return err
	}
	defer runtime.Close()
	vectorMap, err := runtime.Schedule(
		source,
		stackruntime.Name(request.name),
		stackruntime.Address("0.0.0.0"),
		stackruntime.Domain(request.name),
		stackruntime.Manager(endpoint.URL()),
	)
	if err != nil {
		return err
	}
	if !command.Bool("stage") {
		if err := runtime.Deploy(vectorMap); err != nil {
			return err
		}
	}
	fmt.Printf("Vector map runtime: %s\n", endpoint.Reference(request.name))
	return nil
}

type deployment struct {
	control string
	name    string
}

func parse(args cli.Args) (deployment, error) {
	if len(args) < 1 || len(args) > 2 {
		return deployment{}, errors.New("invalid args")
	}
	current := deployment{control: strings.TrimSuffix(strings.TrimSpace(args.Get(0)), ".")}
	if current.control == "" {
		return deployment{}, errors.New("Block Stack is required")
	}
	if len(args) == 1 {
		return current, nil
	}
	target := strings.TrimSuffix(strings.TrimSpace(args.Get(1)), ".")
	if net.ParseIP(strings.Trim(target, "[]")) != nil {
		return deployment{}, fmt.Errorf("invalid deployment domain %q", target)
	}
	name, err := discovery.Name(target)
	if err != nil {
		return deployment{}, err
	}
	current.name = name
	return current, nil
}
