// Copyright 2026 Infranet Technologies, PBC
// Author: Ashish Thakwani
// SPDX-License-Identifier: BUSL-1.1
// Change Date: Four years after first public distribution of this version under BUSL-1.1.
// Change License: MPL-2.0 (see LICENSE).

package initialize

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/microstacks/shell/source"
	"github.com/microstacks/shell/spec"
	"github.com/microstacks/stack/block"
	repository "github.com/microstacks/stack/hub"
	"github.com/urfave/cli"
)

var Cmd = cli.Command{
	Name:      "map",
	Usage:     "Create a filesystem Block Stack router",
	ArgsUsage: "[image://]IMAGE|PATH|HTTPS DOMAIN [COMMAND [ARG...]]",
	Action:    action,
	Flags: []cli.Flag{
		cli.StringFlag{
			Name:  "bridge",
			Usage: "Bridge the router to an existing network",
		},
		cli.StringSliceFlag{
			Name:  "label, l",
			Usage: "Gateway label `KEY=VALUE`",
		},
		cli.StringSliceFlag{
			Name:  "env, e",
			Usage: "Environment variables `KEY=VAL`",
		},
		cli.StringSliceFlag{
			Name:  "volume, v",
			Usage: "Gateway volume mount",
		},
		cli.StringSliceFlag{
			Name:  "command, cmd",
			Usage: "Command to execute",
		},
		cli.StringSliceFlag{
			Name:  "arguments, args",
			Usage: "Command argument",
		},
		cli.BoolFlag{
			Name:  "healthcheck",
			Usage: "Enable image healthcheck",
		},
	},
}

const (
	gatewayImage = "caddy:2"
	edge         = "com.microstacks.edge.local"
	edgeAddress  = "MICROSTACKS_EDGE_ADDRESS"
	bindEnv      = "com.microstacks.block.bind"
)

func action(context *cli.Context) error {
	h, err := repository.Connect(".")
	if err != nil {
		fmt.Printf("Unable to connect to hub: %v\n", err)
		return err
	}

	reference := ""
	domain := "localhost"
	trailing := []string{}
	switch len(context.Args()) {
	case 0:
	case 1:
		domain = context.Args().Get(0)
	default:
		reference = context.Args().Get(0)
		domain = context.Args().Get(1)
		trailing = context.Args()[2:]
	}
	if reference == "" {
		reference = gatewayImage
	}
	parsed, err := source.Parse(reference)
	if err != nil {
		return err
	}
	reference = parsed.Value
	if parsed.Type == source.Local || parsed.Type == source.Remote {
		if len(trailing) > 0 {
			return fmt.Errorf("trailing command cannot be used when exposing an existing Block Stack")
		}
		if parsed.Type == source.Local {
			parsed, err = parsed.Rebase(h.Root, filepath.Join(h.Root, domain))
			if err != nil {
				return err
			}
		}
		gateway, err := h.Lookup(parsed, filepath.Join(h.Root, domain))
		if err != nil {
			return err
		}
		if err := expose(h, gateway, domain, parsed.Value); err != nil {
			return err
		}
		return h.Commit(domain)
	}

	templates, err := gatewayTemplates(context, reference, trailing)
	if err != nil {
		return err
	}

	bridge := context.String("bridge")
	if bridge != "" {
		_, err := h.Gateway(bridge)
		if err != nil {
			fmt.Printf("Unable to get bridge domain: %v\n", err)
			return err
		}
	}

	gateway, err := h.Init(domain, templates...)
	if err != nil {
		fmt.Println("Stack map failed: ", err)
		return err
	}
	if err := h.Commit(domain); err != nil {
		return err
	}

	fmt.Printf("Block stack created: %s\n", gateway.Domain())

	fmt.Printf("Use 'stack mount IMAGE %s/' or 'stack import IMAGE %s/' to create the root block\n", gateway.Domain(), gateway.Domain())

	if bridge != "" {
		fmt.Fprintf(os.Stderr, "Dependency available: %s\n", bridge)
	}
	return nil
}

func gatewayTemplates(context *cli.Context, reference string, trailing []string) ([]block.Template, error) {
	var templates []block.Template

	// Read gateway image metadata without pulling layers on the hub.
	image := spec.Image(reference)
	templates = append(templates, image)

	metadata, err := spec.Metadata(image)
	if err != nil {
		return nil, err
	}
	extracted := spec.Extract(metadata)
	templates = append(templates, extracted...)
	templates = append(templates, block.Env{Key: bindEnv, Value: "true"})
	templates = append(templates, exports(extracted)...)

	for _, label := range context.StringSlice("label") {
		key, value, _ := strings.Cut(label, "=")
		templates = append(templates, block.ContainerLabel{Key: key, Value: value})
	}

	execute, err := spec.CommandTemplates(context, trailing)
	if err != nil {
		return nil, err
	}
	templates = append(templates, execute...)
	if !context.Bool("healthcheck") {
		templates = append(templates, block.Health{Disabled: true})
	}

	for _, env := range context.StringSlice("env") {
		key, value, _ := strings.Cut(env, "=")
		templates = append(templates, block.Env{Key: key, Value: value})
	}

	for _, volume := range context.StringSlice("volume") {
		var source string
		var target string
		var mount string
		source, target, found := strings.Cut(volume, ":")
		if found {
			mount = block.Mount.Bind
		} else {
			mount = block.Mount.Volume
		}
		templates = append(templates, block.Volume{Type: mount, Source: source, Target: target})
	}

	return templates, nil
}

type exposer interface {
	Expose(string, ...block.Template) (block.Block, error)
}

func expose(h exposer, current block.Block, domain string, references ...string) error {
	if current == nil {
		return fmt.Errorf("source block is required")
	}
	domain = strings.TrimSpace(domain)
	if domain == "" {
		return fmt.Errorf("domain is required")
	}

	spec := current.Inspect()
	if len(spec.Endpoints) == 0 {
		return fmt.Errorf("block %s has no endpoints to expose", spec.Path)
	}

	templates := []block.Template{block.Reference{Block: current}}
	if len(references) > 0 && references[0] != "" {
		templates = append(templates, block.Label{Key: source.Label, Value: references[0]})
	}
	if _, err := h.Expose(domain, templates...); err != nil {
		return err
	}

	from, err := current.Address()
	if err != nil {
		from = spec.Path
	}
	fmt.Printf("Exposed %s endpoints as %s\n", from, domain)
	return nil
}

func exports(templates []block.Template) []block.Template {
	exports := make([]block.Template, 0)
	for _, template := range templates {
		endpoint, ok := template.(block.Endpoint)
		if !ok {
			continue
		}
		endpoint.Block = edge
		exports = append(exports, endpoint)
	}
	return exports
}
