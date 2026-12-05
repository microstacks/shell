// Copyright 2026 Infranet Technologies, PBC
// Author: Ashish Thakwani
// SPDX-License-Identifier: BUSL-1.1
// Change Date: Four years after first public distribution of this version under BUSL-1.1.
// Change License: MPL-2.0 (see LICENSE).

package version

import "strings"

var (
	Version = "0.1.0-alpha.2"

	// Build will be overwritten automatically by the build system
	Build = ""

	// GitCommit will be overwritten automatically by the build system
	GitCommit = ""
)

func FullVersion() string {
	return Version + Build
}

func ImageTag() string {
	tag := FullVersion()
	tag = strings.TrimSpace(tag)
	if tag == "" {
		return "latest"
	}
	var builder strings.Builder
	for _, current := range tag {
		switch {
		case current >= 'a' && current <= 'z':
			builder.WriteRune(current)
		case current >= 'A' && current <= 'Z':
			builder.WriteRune(current)
		case current >= '0' && current <= '9':
			builder.WriteRune(current)
		case current == '.', current == '_', current == '-':
			builder.WriteRune(current)
		default:
			builder.WriteByte('-')
		}
	}
	safe := strings.Trim(builder.String(), ".-")
	if safe == "" {
		return "latest"
	}
	return safe
}
