// Copyright 2026 Infranet Technologies, PBC
// Author: Ashish Thakwani
// SPDX-License-Identifier: BUSL-1.1
// Change Date: Four years after first public distribution of this version under BUSL-1.1.
// Change License: MPL-2.0 (see LICENSE).

package source

import stacksource "github.com/microstacks/stack/source"

const (
	Auto   = stacksource.Auto
	Image  = stacksource.Image
	Local  = stacksource.Local
	Remote = stacksource.Remote
	Label  = stacksource.Label
)

type Source = stacksource.Source

var Parse = stacksource.Parse
