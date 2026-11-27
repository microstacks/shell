// Copyright 2026 Infranet Technologies, PBC
// Author: Ashish Thakwani
// SPDX-License-Identifier: BUSL-1.1
// Change Date: Four years after first public distribution of this version under BUSL-1.1.
// Change License: MPL-2.0 (see LICENSE).

package update

import (
	"errors"
	"fmt"
	"strings"

	"github.com/microstacks/shell/spec"
	"github.com/microstacks/shell/target"
	"github.com/microstacks/stack/block"
	repository "github.com/microstacks/stack/hub"
	"github.com/urfave/cli"
)

var Cmd = cli.Command{
	Name:      "update",
	Usage:     "Update a block specification",
	ArgsUsage: "TARGET",
	Flags: []cli.Flag{
		cli.StringSliceFlag{
			Name:  "env-add",
			Usage: "Environment variable to add `KEY=VALUE`",
		},
		cli.StringSliceFlag{
			Name:  "env-rm",
			Usage: "Environment variable to remove",
		},
		cli.StringSliceFlag{
			Name:  "vol-add",
			Usage: "Volume to add",
		},
		cli.StringSliceFlag{
			Name:  "vol-rm",
			Usage: "Volume to remove",
		},
		cli.StringSliceFlag{
			Name:  "label-add",
			Usage: "Label to add `KEY=VALUE`",
		},
		cli.StringSliceFlag{
			Name:  "label-rm",
			Usage: "Label to remove",
		},
		cli.StringFlag{
			Name:  "github",
			Usage: "GitHub repository URL for this stack",
		},
	},
	Action: action,
}

func action(context *cli.Context) error {

	// Argument check
	if len(context.Args()) != 1 {
		cli.ShowSubcommandHelp(context)
		return errors.New("Invalid args!")
	}

	n := context.Args().Get(0)

	hub, err := repository.Connect(".")
	if err != nil {
		fmt.Printf("Unable to connect to hub: %v\n", err)
		return err
	}

	current, err := target.Resolve(hub, n)
	if err != nil {
		fmt.Printf("Unable to find target: %s\n", err)
		return err
	}
	var updates []block.Modify

	if github := strings.TrimSpace(context.String("github")); github != "" {
		if _, exists := current.Inspect().Labels[spec.GithubLabel]; exists {
			updates = append(updates, block.Label{Key: spec.GithubLabel}.Remove())
		}
		updates = append(updates, block.Label{Key: spec.GithubLabel, Value: github}.Add())
	}

	for _, label := range context.StringSlice("label-add") {
		key, value := keyValue(label)
		updates = append(updates, block.ContainerLabel{Key: key, Value: value}.Add())
	}

	for _, label := range context.StringSlice("label-rm") {
		key, _ := keyValue(label)
		updates = append(updates, block.ContainerLabel{Key: key}.Remove())
	}

	for _, env := range context.StringSlice("env-add") {
		key, value := keyValue(env)
		updates = append(updates, block.Env{Key: key, Value: value}.Add())
	}

	for _, env := range context.StringSlice("env-rm") {
		key, _ := keyValue(env)
		updates = append(updates, block.Env{Key: key}.Remove())
	}

	for _, vol := range context.StringSlice("vol-add") {
		var _type string
		var source string
		var target string
		fmt.Sscanf(vol, "type=%s,source=%s,target=%s", &_type, &source, &target)
		updates = append(updates, block.Volume{Type: _type, Source: source, Target: target}.Add())
	}

	for _, vol := range context.StringSlice("vol-rm") {
		var _type string
		var source string
		var target string
		fmt.Sscanf(vol, "type=%s,source=%s,target=%s", &_type, &source, &target)
		updates = append(updates, block.Volume{Type: _type, Source: source, Target: target}.Remove())
	}

	_, err = current.Update(updates...)

	if err != nil {
		fmt.Printf("Unable to update block: %s\n", err)
		return err
	}
	if err := hub.Commit(current.Domain()); err != nil {
		return err
	}

	fmt.Printf("Successfully updated block: %s\n", n)

	return nil
}

func keyValue(entry string) (string, string) {
	key, value, _ := strings.Cut(entry, "=")
	return key, value
}
