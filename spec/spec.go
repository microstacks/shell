// Copyright 2026 Infranet Technologies, PBC
// Author: Ashish Thakwani
// SPDX-License-Identifier: BUSL-1.1
// Change Date: Four years after first public distribution of this version under BUSL-1.1.
// Change License: MPL-2.0 (see LICENSE).

package spec

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/distribution/reference"
	"github.com/microstacks/shell/discovery"
	"github.com/microstacks/stack/block"
	"github.com/microstacks/stack/image"
	"github.com/urfave/cli"
)

const GithubLabel = "com.microstacks.github"

func Flags() []cli.Flag {
	return []cli.Flag{
		cli.StringSliceFlag{
			Name:  "env, e",
			Usage: "Environment variables `KEY=VAL`",
		},
		cli.StringSliceFlag{
			Name:  "label, l",
			Usage: "Block label `KEY=VALUE`",
		},
		cli.StringSliceFlag{
			Name:  "endpoint, ep",
			Usage: "Published endpoint `PORT/PROTOCOL`",
		},
		cli.StringSliceFlag{
			Name:  "mask",
			Usage: "Mask image endpoint `PORT/PROTOCOL` from parent exports",
		},
		cli.StringSliceFlag{
			Name:  "require",
			Usage: "Require dependency endpoint `HOST:PORT` before starting the task",
		},
		cli.StringSliceFlag{
			Name:  "volume, v",
			Usage: "Volume mount `SOURCE:TARGET`",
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
		cli.BoolFlag{
			Name:  "no-restart",
			Usage: "Do not restart the task after the container exits",
		},
	}
}

func Image(ref string) block.Image {
	named, err := reference.ParseNormalizedNamed(ref)
	if err != nil {
		tokens := strings.Split(ref, ":")
		image := block.Image{Name: tokens[0], Version: "latest"}
		if len(tokens) > 1 {
			image.Version = tokens[1]
		}
		return image
	}
	version := "latest"
	if parts := reference.ReferenceRegexp.FindStringSubmatch(named.String()); len(parts) == 4 && parts[2] != "" {
		version = parts[2]
	}
	return block.Image{Name: reference.FamiliarName(named), Version: version}
}

func Decode(context *cli.Context, metadata image.Defaults) ([]block.Template, error) {
	return DecodeWithTrailing(context, metadata, nil)
}

func DecodeWithTrailing(context *cli.Context, metadata image.Defaults, trailing []string) ([]block.Template, error) {
	var templates []block.Template
	var mounts []block.Volume

	templates = append(templates, metadata.Templates...)

	for _, env := range context.StringSlice("env") {
		key, value, _ := strings.Cut(env, "=")
		templates = append(templates, block.Env{Key: key, Value: value})
	}

	for _, label := range context.StringSlice("label") {
		key, value, _ := strings.Cut(label, "=")
		templates = append(templates, block.ContainerLabel{Key: key, Value: value})
	}

	for _, entry := range context.StringSlice("volume") {
		volume, err := Volume(entry)
		if err != nil {
			return nil, err
		}
		mounts = append(mounts, volume)
		templates = append(templates, volume)
	}

	execute, err := CommandTemplates(context, trailing)
	if err != nil {
		return nil, err
	}
	templates = append(templates, execute...)

	masked, err := Endpoints(context.StringSlice("mask"))
	if err != nil {
		return nil, err
	}
	for _, endpoint := range masked {
		templates = append(templates, Mask{Endpoint: endpoint})
	}

	for _, endpoint := range context.StringSlice("endpoint") {
		parsed, err := Endpoint(endpoint)
		if err != nil {
			return nil, err
		}
		templates = append(templates, parsed)
	}

	if !context.Bool("healthcheck") {
		templates = append(templates, block.Health{Disabled: true})
	}
	if context.Bool("no-restart") {
		templates = append(templates, block.Label{Key: block.RESTART, Value: block.RESTART_NONE})
	}

	for _, volume := range Override(metadata.Volumes, mounts) {
		templates = append([]block.Template{volume}, templates...)
	}

	return templates, nil
}

func CommandTemplates(context *cli.Context, trailing []string) ([]block.Template, error) {
	command := context.StringSlice("command")
	arguments := context.StringSlice("arguments")
	if len(trailing) > 0 {
		if !hasCommandSeparator(context) {
			return nil, fmt.Errorf("container command must follow --")
		}
		if len(command) > 0 || len(arguments) > 0 {
			return nil, fmt.Errorf("cannot use trailing command with --command or --arguments")
		}
		return []block.Template{
			block.Execute{Command: []string{trailing[0]}, Args: trailing[1:]},
		}, nil
	}

	var templates []block.Template
	if len(command) > 0 {
		templates = append(templates, block.Execute{Command: command})
	}

	if len(arguments) > 0 {
		templates = append(templates, block.Execute{Args: arguments})
	}

	return templates, nil
}

func hasCommandSeparator(context *cli.Context) bool {
	command := context.Command.Name
	if command == "" {
		return false
	}
	for index, arg := range os.Args {
		if arg != command {
			continue
		}
		for _, subarg := range os.Args[index+1:] {
			if subarg == "--" {
				return true
			}
		}
	}
	return false
}

func Endpoints(values []string) ([]block.Endpoint, error) {
	endpoints := make([]block.Endpoint, 0, len(values))
	for _, value := range values {
		endpoint, err := Endpoint(value)
		if err != nil {
			return nil, err
		}
		endpoints = append(endpoints, endpoint)
	}
	return endpoints, nil
}

func Endpoint(value string) (block.Endpoint, error) {
	var endpoint block.Endpoint
	fmt.Sscanf(value, "%d/%s", &endpoint.Port, &endpoint.Protocol)
	if endpoint.Port == 0 || strings.TrimSpace(endpoint.Protocol) == "" {
		return endpoint, fmt.Errorf("invalid endpoint %q: expected PORT/PROTOCOL", value)
	}
	return endpoint, nil
}

type Mask struct {
	Endpoint block.Endpoint
}

func (mask Mask) Apply(target block.Block) (block.Block, error) {
	return mask.Endpoint.Remove(nil)(target)
}

func Volume(notation string) (block.Volume, error) {
	pair := strings.SplitN(notation, ":", 2)
	if len(pair) != 2 {
		return block.Volume{
			Type:   block.Mount.Volume,
			Source: notation,
		}, nil
	}

	source := pair[0]
	target := pair[1]
	if strings.HasPrefix(source, ".") {
		absolute, err := filepath.Abs(source)
		if err != nil {
			return block.Volume{}, err
		}
		return block.Volume{
			Type:   block.Mount.Bind,
			Source: absolute,
			Target: target,
		}, nil
	}

	if filepath.IsAbs(source) {
		return block.Volume{
			Type:   block.Mount.Bind,
			Source: source,
			Target: target,
		}, nil
	}

	return block.Volume{
		Type:   block.Mount.Volume,
		Source: source,
		Target: target,
	}, nil
}

func Metadata(manifest block.Image, urls ...string) (image.Defaults, error) {
	return image.Metadata(manifest, endpoints(urls...)...)
}

func endpoints(urls ...string) []string {
	seen := map[string]bool{}
	var values []string
	for _, url := range urls {
		url = strings.TrimSpace(url)
		if url != "" && !seen[url] {
			seen[url] = true
			values = append(values, url)
		}
	}
	if local := discovery.Local().URL(); local != "" && !seen[local] {
		values = append(values, local)
	}
	return values
}

func Override(volumes []block.Volume, mounts []block.Volume) []block.Volume {
	var filtered []block.Volume
	for _, volume := range volumes {
		replaced := false
		for _, mount := range mounts {
			if volume.Target != "" && volume.Target == mount.Target {
				replaced = true
				break
			}
		}
		if !replaced {
			filtered = append(filtered, volume)
		}
	}
	return filtered
}
