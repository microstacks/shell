// Copyright 2026 Infranet Technologies, PBC
// Author: Ashish Thakwani
// SPDX-License-Identifier: BUSL-1.1
// Change Date: Four years after first public distribution of this version under BUSL-1.1.
// Change License: MPL-2.0 (see LICENSE).

package main

import (
	"fmt"
	"io"
	"log"
	"os"

	"github.com/microstacks/shell/app"
)

func main() {
	log.SetOutput(io.Discard)
	if err := app.App().Run(os.Args); err != nil {
		if err.Error() != "" {
			fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		}
		os.Exit(1)
	}
}
