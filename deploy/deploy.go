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
	"strings"

	"github.com/microstacks/shell/discovery"
	repository "github.com/microstacks/stack/hub"
	"github.com/microstacks/stack/scheduler"
	"github.com/urfave/cli"
)

var Cmd = cli.Command{
	Name:      "deploy",
	Usage:     "Deploy a Block Stack as a Vector Map",
	ArgsUsage: "BLOCK-STACK|GITHUB-REPO|STACKHUB-URL [LOCAL-DOMAIN|IP|0.0.0.0]",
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
	var names []string
	if directory == "" {
		directory = request.control
	} else {
		names = []string{request.control}
	}
	source, err := repository.ResolveForDeploy(directory, names...)
	if err != nil {
		return err
	}
	if request.name == "" {
		request.name, err = discovery.Domain(source.Name)
		if err != nil {
			return err
		}
	}
	address, domain := request.address, ""
	if address == "" {
		domain = request.name
	}
	endpoint := discovery.Local()
	engine, err := scheduler.Connect(endpoint.URL())
	if err != nil {
		return err
	}
	defer engine.Close()
	vectorMap, err := engine.Stage(
		source,
		scheduler.Name(request.name),
		scheduler.Address(address),
		scheduler.Domain(domain),
		scheduler.Endpoint(endpoint.URL()),
	)
	if err != nil {
		return err
	}
	if !command.Bool("stage") {
		if err := engine.Deploy(vectorMap); err != nil {
			return err
		}
	}
	fmt.Printf("Vector map runtime: %s\n", endpoint.Reference(request.name))
	return nil
}

type deployment struct {
	control string
	name    string
	address string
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
	target := strings.TrimSpace(args.Get(1))
	host := target
	if strings.HasPrefix(target, "[") && strings.HasSuffix(target, "]") {
		host = target[1 : len(target)-1]
	}
	if ip := net.ParseIP(host); ip != nil {
		if !ip.Equal(net.IPv4zero) && !ip.IsGlobalUnicast() && !ip.IsLoopback() && !(ip.To4() != nil && ip.IsLinkLocalUnicast()) {
			return deployment{}, fmt.Errorf("invalid deployment IP %q: expected a unicast address or 0.0.0.0", target)
		}
		current.address = ip.String()
		return current, nil
	}
	name, err := discovery.Name(target)
	if err != nil {
		return deployment{}, err
	}
	if !strings.HasSuffix(name, ".local") {
		return deployment{}, fmt.Errorf("invalid deployment domain %q: expected a .local domain, a unicast IP, or 0.0.0.0", target)
	}
	current.name = name
	return current, nil
}
