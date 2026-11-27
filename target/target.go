// Copyright 2026 Infranet Technologies, PBC
// Author: Ashish Thakwani
// SPDX-License-Identifier: BUSL-1.1
// Change Date: Four years after first public distribution of this version under BUSL-1.1.
// Change License: MPL-2.0 (see LICENSE).

package target

import (
	"github.com/microstacks/stack/block"
	"github.com/microstacks/stack/hub"
)

type Registry interface {
	Resolve(string) (block.Block, error)
}

func Resolve(registry Registry, notation string) (block.Block, error) {
	return registry.Resolve(notation)
}

var _ Registry = (*hub.Repository)(nil)
