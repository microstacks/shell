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
	"net/url"
	"strconv"
	"strings"

	"github.com/microstacks/shell/discovery"
	"github.com/microstacks/stack/block"
	repository "github.com/microstacks/stack/hub"
	"github.com/microstacks/stack/scheduler"
	"github.com/urfave/cli"
)

const openURLLabel = "com.microstacks.block.open.url"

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
	source, err := repository.Resolve(directory, names...)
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
	staged := command.Bool("stage")
	if !staged {
		if err := engine.Deploy(vectorMap); err != nil {
			return err
		}
	}
	fmt.Printf("Vector map runtime: %s\n", endpoint.Reference(request.name))
	if !staged {
		if link := openURL(source, request); link != "" {
			fmt.Printf("Open: %s\n", link)
		}
	}
	return nil
}

func openURL(source repository.Stack, request deployment) string {
	for _, candidate := range source.Blocks {
		router := candidate.Inspect()
		if router.Type == block.GATEWAY {
			return browserURL(router.Labels[openURLLabel], request)
		}
	}
	return ""
}

func browserURL(template string, request deployment) string {
	const placeholder = "{host}"
	const marker = "stack.invalid"
	scheme, rest, ok := strings.Cut(template, "://")
	if !ok || (scheme != "http" && scheme != "https") || !strings.HasPrefix(rest, placeholder) ||
		strings.Count(template, placeholder) != 1 {
		return ""
	}
	link, err := url.Parse(strings.Replace(template, placeholder, marker, 1))
	if err != nil || link.User != nil || link.Hostname() != marker {
		return ""
	}
	port := link.Port()
	if port != "" {
		if n, err := strconv.ParseUint(port, 10, 16); err != nil || n == 0 {
			return ""
		}
	}
	if request.address == "0.0.0.0" {
		return strings.Replace(link.String(), marker, "<deployment-host>", 1)
	}
	host := request.name
	if request.address != "" {
		host = request.address
	}
	if host == "" {
		return ""
	}
	switch {
	case port != "":
		link.Host = net.JoinHostPort(host, port)
	case strings.Contains(host, ":"):
		link.Host = "[" + host + "]"
	default:
		link.Host = host
	}
	return link.String()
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
	current := deployment{control: strings.TrimSpace(args.Get(0))}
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
