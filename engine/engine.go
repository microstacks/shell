// Copyright 2026 Infranet Technologies, PBC
// Author: Ashish Thakwani
// SPDX-License-Identifier: BUSL-1.1
// Change Date: Four years after first public distribution of this version under BUSL-1.1.
// Change License: MPL-2.0 (see LICENSE).

package engine

import backend "github.com/docker/docker/client"

func Connect(url string) (*backend.Client, error) {
	if url == "" || url == "localhost" {
		return backend.NewClientWithOpts(
			backend.FromEnv,
			backend.WithAPIVersionNegotiation(),
		)
	}

	return backend.NewClientWithOpts(
		backend.WithHost(url),
		backend.WithAPIVersionNegotiation(),
	)
}
