// Copyright 2026 Infranet Technologies, PBC
// Author: Ashish Thakwani
// SPDX-License-Identifier: BUSL-1.1
// Change Date: Four years after first public distribution of this version under BUSL-1.1.
// Change License: MPL-2.0 (see LICENSE).

package version

import "testing"

func TestImageTagSanitizesFullVersion(t *testing.T) {
	originalVersion := Version
	originalBuild := Build
	t.Cleanup(func() {
		Version = originalVersion
		Build = originalBuild
	})

	Version = "0.1.0"
	Build = "+dev build"

	if got, want := ImageTag(), "0.1.0-dev-build"; got != want {
		t.Fatalf("ImageTag() = %q, want %q", got, want)
	}
}

func TestImageTagFallsBackToLatest(t *testing.T) {
	originalVersion := Version
	originalBuild := Build
	t.Cleanup(func() {
		Version = originalVersion
		Build = originalBuild
	})

	Version = ""
	Build = "+"

	if got, want := ImageTag(), "latest"; got != want {
		t.Fatalf("ImageTag() = %q, want %q", got, want)
	}
}
