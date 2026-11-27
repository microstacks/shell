// Copyright 2026 Infranet Technologies, PBC
// Author: Ashish Thakwani
// SPDX-License-Identifier: BUSL-1.1
// Change Date: Four years after first public distribution of this version under BUSL-1.1.
// Change License: MPL-2.0 (see LICENSE).

package diff

import (
	"encoding/json"
	"errors"
	"fmt"

	"github.com/microstacks/shell/discovery"
	repository "github.com/microstacks/stack/hub"
	"github.com/microstacks/stack/scheduler"
	"github.com/urfave/cli"
)

var Cmd = cli.Command{
	Name:      "diff",
	Usage:     "Compare a Block Stack with a Vector Map",
	ArgsUsage: "VECTOR-MAP",
	Action:    action,
	Flags: []cli.Flag{
		cli.BoolFlag{
			Name:  "json",
			Usage: "Print diff as JSON",
		},
	},
}

func action(command *cli.Context) error {
	if len(command.Args()) != 1 {
		cli.ShowSubcommandHelp(command)
		return errors.New("invalid args")
	}

	target, err := discovery.Resolve(command.Args().First())
	if err != nil {
		return err
	}
	engine, err := scheduler.Connect(target.Endpoint.URL())
	if err != nil {
		return err
	}
	defer engine.Close()

	maps, err := engine.Maps()
	if err != nil {
		return err
	}
	mapping, err := maps.Find(target.Map)
	if err != nil {
		return err
	}

	if mapping.Location == "" {
		return fmt.Errorf("vector map %s has no filesystem Block Stack location", mapping.Name)
	}
	stacks, err := repository.Read(mapping.Location, mapping.Control)
	if err != nil {
		return err
	}
	source, found := stacks[mapping.Control]
	if !found {
		return fmt.Errorf("block stack %s not found at %s", mapping.Control, mapping.Location)
	}
	changes, err := engine.Diff(mapping, source)
	if err != nil {
		return err
	}
	if len(changes) == 0 {
		if command.Bool("json") {
			output(nil)
			return nil
		}
		fmt.Printf("No differences between %s and %s\n", mapping.Control, mapping.Name)
		return nil
	}

	if command.Bool("json") {
		output(changes)
	} else {
		print(changes)
	}
	return cli.NewExitError("", 1)
}

func print(changes []scheduler.Change) {
	fmt.Printf("%-10s %-44s %-34s %-34s %s\n", "STATUS", "VECTOR", "BLOCK", "REVISION", "REASON")
	for _, change := range changes {
		fmt.Printf("%-10s %-44s %-34s %-34s %s\n", change.Status, change.Address, empty(change.Block), empty(change.Vector), change.Reason)
	}

	var wrote bool
	for _, change := range changes {
		if change.Status != "changed" {
			continue
		}
		if !wrote {
			fmt.Println()
			wrote = true
		}
		fmt.Println(change.Address)
		for _, detail := range change.Details {
			fmt.Printf("  %s: %s -> %s\n", detail.Field, empty(detail.Block), empty(detail.Vector))
		}
	}
}

func output(changes []scheduler.Change) {
	if changes == nil {
		changes = []scheduler.Change{}
	}
	payload, err := json.MarshalIndent(struct {
		Changes []scheduler.Change `json:"changes"`
	}{Changes: changes}, "", "  ")
	if err != nil {
		fmt.Println(`{"changes":[]}`)
		return
	}
	fmt.Println(string(payload))
}

func empty(value string) string {
	if value == "" {
		return "-"
	}
	return value
}
