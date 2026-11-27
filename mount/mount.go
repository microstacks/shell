// Copyright 2026 Infranet Technologies, PBC
// Author: Ashish Thakwani
// SPDX-License-Identifier: BUSL-1.1
// Change Date: Four years after first public distribution of this version under BUSL-1.1.
// Change License: MPL-2.0 (see LICENSE).

package mount

import (
	"errors"
	"fmt"
	"net"
	"path"
	"strconv"
	"strings"

	"github.com/microstacks/shell/link"
	"github.com/microstacks/shell/source"
	"github.com/microstacks/shell/spec"
	object "github.com/microstacks/shell/target"
	"github.com/microstacks/stack/block"
	"github.com/microstacks/stack/component"
	repository "github.com/microstacks/stack/hub"
	"github.com/microstacks/stack/service"
	"github.com/urfave/cli"
)

var Cmd = cli.Command{
	Name:      "mount",
	Usage:     "Mount an image or linked block as a component route",
	ArgsUsage: "[image://]IMAGE|BLOCK|PATH|HTTPS ADDRESS... [COMMAND [ARG...]]",
	Action:    action(block.COMPONENT),
	Flags:     mountFlags(),
}

var ImportCmd = cli.Command{
	Name:      "import",
	Usage:     "Import an image or linked block as a service dependency",
	ArgsUsage: "[image://]IMAGE|BLOCK|PATH|HTTPS ADDRESS... [COMMAND [ARG...]]",
	Action:    action(block.SERVICE),
	Flags:     importFlags(),
}

const (
	http       = "com.microstacks.block.http.port"
	bindEnv    = "com.microstacks.block.bind"
	waitForEnv = "com.microstacks.require.endpoint"
)

func mountFlags() []cli.Flag {
	flags := spec.Flags()
	flags = append(flags,
		cli.BoolFlag{
			Name:  "relative, r",
			Usage: "Strip a path prefix before forwarding to the component (default)",
		},
		cli.BoolFlag{
			Name:  "absolute",
			Usage: "Preserve the full incoming path when forwarding to the component",
		},
		cli.StringFlag{
			Name:  "base, b",
			Usage: "Base path stripped in relative mode",
		},
		cli.BoolFlag{
			Name:  "parents, p",
			Usage: "Create intermediate parent components",
		},
		cli.IntFlag{
			Name:  "http-port",
			Usage: "Treat the image as an HTTP component on `PORT`",
		},
		cli.StringFlag{
			Name:  "github",
			Usage: "GitHub repository URL for this stack",
		},
	)
	return flags
}

func importFlags() []cli.Flag {
	flags := spec.Flags()
	flags = append(flags,
		cli.BoolFlag{
			Name:  "parents, p",
			Usage: "Create intermediate parent components",
		},
	)
	return flags
}

func action(kind string) cli.ActionFunc {
	return func(context *cli.Context) error {
		if len(context.Args()) < 2 {
			cli.ShowSubcommandHelp(context)
			return errors.New("Invalid args!")
		}

		args, required := mountArgs(context.Args(), context.StringSlice("require"))
		parsed, err := source.Parse(args.Get(0))
		if err != nil {
			return err
		}
		destinations := args[1:]
		if parsed.Linked(destinations...) {
			return createLinks(context, parsed.Value, destinations, kind)
		}

		targets, trailing := imageTargets(context, destinations)
		for _, destination := range targets {
			if err := createImage(context, parsed, destination, kind, trailing, required); err != nil {
				return err
			}
		}
		return nil
	}
}

func createLinks(context *cli.Context, source string, destinations cli.Args, kind string) error {
	for _, destination := range destinations {
		if err := link.Create(context, source, destination, kind); err != nil {
			return err
		}
	}
	return nil
}

func imageTargets(context *cli.Context, destinations cli.Args) ([]string, []string) {
	return imageTargetsWith(destinations, func(destination string) bool {
		return knownDestination(context, destination)
	})
}

func imageTargetsWith(destinations cli.Args, known func(string) bool) ([]string, []string) {
	if len(destinations) <= 1 || !allKnownDestinations(destinations, known) {
		return []string{destinations.Get(0)}, destinations[1:]
	}
	return []string(destinations), nil
}

func allKnownDestinations(destinations cli.Args, known func(string) bool) bool {
	for _, destination := range destinations {
		if !known(destination) {
			return false
		}
	}
	return true
}

func knownDestination(context *cli.Context, destination string) bool {
	hub, err := repository.Connect(".")
	if err != nil {
		return false
	}
	domain, _ := block.Parse(destination)
	if domain == "" {
		return false
	}
	_, err = hub.Gateway(domain)
	return err == nil
}

func createImage(context *cli.Context, input source.Source, destination string, kind string, trailing []string, required []string) error {
	if len(trailing) > 0 && input.Type != source.Image {
		if hub, err := repository.Connect("."); err == nil {
			if _, err := object.Resolve(hub, input.Value); err == nil {
				return fmt.Errorf("trailing command cannot be used when mounting or importing an existing block")
			}
		}
	}

	image := spec.Image(input.Value)
	domain, address := block.Parse(destination)
	if address == "" {
		address = block.ROOT
	}

	metadata, err := spec.Metadata(image)
	if err != nil {
		return err
	}

	templates, err := spec.DecodeWithTrailing(context, metadata, trailing)
	if err != nil {
		return err
	}
	templates = append(templates, block.Env{Key: bindEnv, Value: "true"})
	if len(required) > 0 {
		templates = append(templates, block.Env{Key: waitForEnv, Value: strings.Join(required, ",")})
	}
	if context.Bool("relative") && context.Bool("absolute") {
		return fmt.Errorf("--relative and --absolute cannot be used together")
	}
	if kind == block.COMPONENT && context.Bool("absolute") {
		templates = append(templates, block.Absolute{})
	}
	if kind == block.COMPONENT && !context.Bool("absolute") && context.String("base") != "" {
		templates = append(templates, block.Relative{Prefix: context.String("base")})
	}
	if kind == block.COMPONENT {
		if github := strings.TrimSpace(context.String("github")); github != "" {
			templates = append(templates, block.Label{Key: spec.GithubLabel, Value: github})
		}
	}

	hub, err := repository.Connect(".")
	if err != nil {
		fmt.Printf("Unable to connect to hub: %v\n", err)
		return err
	}

	gateway, err := hub.Gateway(domain)
	if err != nil {
		fmt.Printf("Unable to get gateway: %v\n", err)
		return err
	}

	root, err := gateway.Root()
	if err != nil {
		if address != block.ROOT {
			return fmt.Errorf("cannot add block to %s: root block not found", destination)
		}
		if kind == block.COMPONENT && context.Int("http-port") > 0 {
			port, failure := httpPort(context.Int("http-port"))
			if failure != nil {
				fmt.Printf("Unable to configure HTTP port: %v\n", failure)
				return failure
			}
			templates = append(templates,
				block.Endpoint{Port: port, Protocol: "tcp"},
				block.Label{Key: http, Value: fmt.Sprintf("%d", port)},
			)
		}

		child, err := block.Spec(templates...).Apply(create(kind, image, image.Name))
		if err != nil {
			return saved(hub, domain, nil, kind, err)
		}
		mounted, err := gateway.Root(child)
		return saved(hub, domain, mounted, kind, err)
	}

	if kind == block.COMPONENT && context.Int("http-port") > 0 {
		port, err := httpPort(context.Int("http-port"))
		if err != nil {
			fmt.Printf("Unable to configure HTTP port: %v\n", err)
			return err
		}
		templates = append(templates,
			block.Endpoint{Port: port, Protocol: "tcp"},
			block.Label{Key: http, Value: fmt.Sprintf("%d", port)},
		)
	}

	var mounted block.Block
	switch kind {
	case block.COMPONENT:
		if context.Bool("parents") {
			mounted, err = parents(root, image, address, block.COMPONENT, templates)
		} else {
			mounted, err = direct(root, image, address, block.COMPONENT, templates)
		}
	case block.SERVICE:
		if context.Bool("parents") {
			mounted, err = parents(root, image, address, block.SERVICE, templates)
		} else {
			mounted, err = direct(root, image, address, block.SERVICE, templates)
		}
	default:
		return fmt.Errorf("unsupported block kind: %s", kind)
	}
	return saved(hub, domain, mounted, kind, err)
}

func saved(registry *repository.Repository, domain string, mounted block.Block, kind string, err error) error {
	if err != nil {
		return done(mounted, kind, err)
	}
	if err := registry.Commit(domain); err != nil {
		return err
	}
	return done(mounted, kind, nil)
}

func mountArgs(args cli.Args, required []string) (cli.Args, []string) {
	required = normalizeRequired(required)
	for len(args) > 0 && endpointAddress(args[0]) {
		required = append(required, args[0])
		args = args[1:]
	}
	return args, required
}

func normalizeRequired(values []string) []string {
	var endpoints []string
	for _, value := range values {
		for _, endpoint := range strings.Split(value, ",") {
			endpoint = strings.TrimSpace(endpoint)
			if endpoint != "" {
				endpoints = append(endpoints, endpoint)
			}
		}
	}
	return endpoints
}

func endpointAddress(value string) bool {
	host, port, err := net.SplitHostPort(value)
	if err != nil || strings.TrimSpace(host) == "" {
		return false
	}
	number, err := strconv.Atoi(port)
	return err == nil && number > 0 && number <= 65535
}

func httpPort(port int) (uint16, error) {
	if port < 0 || port > 65535 {
		return 0, fmt.Errorf("--http-port must be between 0 and 65535")
	}
	return uint16(port), nil
}

func done(mounted block.Block, kind string, err error) error {
	if err != nil {
		fmt.Printf("Unable to mount block: %s\n", err)
		return err
	}
	endpoint, err := mounted.Address()
	if err != nil {
		fmt.Printf("Successfully mounted to %s\n", mounted.Inspect().Path)
		return nil
	}

	fmt.Printf("Successfully mounted to %s\n", endpoint)
	return nil
}

func direct(root block.Block, image block.Image, address string, kind string, templates []block.Template) (block.Block, error) {
	parent, err := root.Locate(address)
	if err != nil {
		parent, err = root.Locate(path.Dir(address))
		if err != nil {
			return nil, fmt.Errorf("unable to get block at %s or its parent: %w", address, err)
		}
	} else {
		address = address + "/" + image.Name
	}

	return parent.Stack(create(kind, image, path.Base(address)), templates...)
}

func parents(root block.Block, image block.Image, address string, kind string, templates []block.Template) (block.Block, error) {
	segments := strings.Split(strings.Trim(address, "/"), "/")

	current := root
	var mounted block.Block

	for index, segment := range segments {
		if segment == "" {
			continue
		}

		last := index == len(segments)-1

		child, err := current.Locate(segment)
		if err == nil {
			if last {
				mounted, err = child.Stack(
					create(kind, image, image.Name),
					templates...,
				)
				if err != nil {
					return nil, err
				}
			} else {
				current = child
			}
			continue
		}

		if last {
			mounted, err = current.Stack(
				create(kind, image, segment),
				templates...,
			)
		} else {
			kind := block.COMPONENT
			if current.Inspect().Type == block.SERVICE {
				kind = block.SERVICE
			}
			fmt.Printf("Creating intermediate %s: %s\n", kind, strings.Join(append([]string{""}, segments[:index+1]...), "/"))
			child, err = current.Stack(
				create(kind, image, segment),
			)
			if err != nil {
				return nil, fmt.Errorf("failed to create intermediate component /%s: %w",
					strings.Join(segments[:index+1], "/"), err)
			}
			current = child
			continue
		}

		if err != nil {
			return nil, fmt.Errorf("failed to create component /%s: %w",
				strings.Join(segments[:index+1], "/"), err)
		}
	}

	return mounted, nil
}

func create(kind string, image block.Image, name string) block.Block {
	tag := block.Tag(name)

	switch kind {
	case block.SERVICE:
		return service.Block(image, tag)
	default:
		return component.Block(image, tag)
	}
}
