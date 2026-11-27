// Copyright 2026 Infranet Technologies, PBC
// Author: Ashish Thakwani
// SPDX-License-Identifier: BUSL-1.1
// Change Date: Four years after first public distribution of this version under BUSL-1.1.
// Change License: MPL-2.0 (see LICENSE).

package app

import (
	"bytes"
	"strings"
	"testing"

	"github.com/urfave/cli"
)

func TestHelpGroupsStacksAndMaps(t *testing.T) {
	application := App()
	var output bytes.Buffer
	application.Writer = &output

	if err := cli.ShowAppHelp(&cli.Context{App: application}); err != nil {
		t.Fatal(err)
	}
	help := output.String()
	if !strings.Contains(help, "NAME:\n   Microstacks - Stack Management System") {
		t.Fatalf("help does not contain the Microstacks product name:\n%s", help)
	}
	for _, heading := range []string{"Block Stack:", "Vector Map:"} {
		if !strings.Contains(help, heading) {
			t.Fatalf("help does not contain %q:\n%s", heading, help)
		}
	}
	if strings.Contains(help, "Block Tree:") || strings.Contains(help, "\n   Domain:") {
		t.Fatalf("help contains obsolete command groups:\n%s", help)
	}
	if strings.Contains(help, "Control Plane") || strings.Contains(help, "Data Plane") {
		t.Fatalf("help contains obsolete plane terminology:\n%s", help)
	}
	if strings.Contains(help, "\n   Board:") {
		t.Fatalf("help contains the obsolete Board group:\n%s", help)
	}
	if !within(help, "Block Stack:", "Vector Map:", "map") {
		t.Fatalf("map is not listed under the Block Stack group:\n%s", help)
	}
	if !within(help, "Runtime:", "GLOBAL OPTIONS:", "info") {
		t.Fatalf("info is not listed under the Runtime group:\n%s", help)
	}
	for _, command := range []string{"deploy", "scale", "snap", "kill"} {
		if !strings.Contains(strings.SplitN(help, "Vector Map:", 2)[1], "\n     "+command+" ") {
			t.Fatalf("%s is not listed under the Vector Map group:\n%s", command, help)
		}
	}
	for _, command := range []string{"join", "leave", "stop"} {
		if strings.Contains(help, "\n     "+command+" ") {
			t.Fatalf("help contains removed command %s:\n%s", command, help)
		}
	}
}

func TestInstallerLifecycleCommandsAreAbsent(t *testing.T) {
	application := App()
	for _, command := range application.Commands {
		if command.Name == "daemon" || command.Name == "init" || command.Name == "deinit" {
			t.Fatalf("installer lifecycle command %s is registered", command.Name)
		}
	}
}

func within(value, start, end, command string) bool {
	section := strings.SplitN(value, start, 2)
	if len(section) != 2 {
		return false
	}
	section = strings.SplitN(section[1], end, 2)
	return strings.Contains(section[0], "\n     "+command+" ")
}
