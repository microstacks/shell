// Copyright 2026 Infranet Technologies, PBC
// Author: Ashish Thakwani
// SPDX-License-Identifier: BUSL-1.1
// Change Date: Four years after first public distribution of this version under BUSL-1.1.
// Change License: MPL-2.0 (see LICENSE).

package rm

import (
	"strings"
	"testing"

	"github.com/urfave/cli"
)

func TestRejectsVectorMapReference(t *testing.T) {
	application := cli.NewApp()
	application.Commands = []cli.Command{Cmd}
	err := application.Run([]string{"stack", "rm", "docker://site.example"})
	if err == nil || !strings.Contains(err.Error(), "use stack kill") {
		t.Fatalf("rm error = %v", err)
	}
}

func TestLinksRequiresRecursiveRemoval(t *testing.T) {
	application := cli.NewApp()
	application.Commands = []cli.Command{Cmd}
	err := application.Run([]string{"stack", "rm", "--links", "site"})
	if err == nil || !strings.Contains(err.Error(), "--links requires --recurse") {
		t.Fatalf("rm error = %v", err)
	}
}
