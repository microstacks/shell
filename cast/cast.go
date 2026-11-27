// Copyright 2026 Infranet Technologies, PBC
// Author: Ashish Thakwani
// SPDX-License-Identifier: BUSL-1.1
// Change Date: Four years after first public distribution of this version under BUSL-1.1.
// Change License: MPL-2.0 (see LICENSE).

package cast

import (
	"github.com/microstacks/stack/block"
	"github.com/microstacks/stack/component"
	"github.com/microstacks/stack/service"
)

// Block restores the type-specific behavior of a generic block.
func Block(base block.Block) block.Block {
	switch base.Inspect().Type {
	case block.COMPONENT:
		return component.Component{Block: base}
	case block.SERVICE:
		return service.Service{Block: base}
	default:
		return base
	}
}
