// Copyright 2026 Infranet Technologies, PBC
// Author: Ashish Thakwani
// SPDX-License-Identifier: BUSL-1.1
// Change Date: Four years after first public distribution of this version under BUSL-1.1.
// Change License: MPL-2.0 (see LICENSE).

package app

import (
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

func TestShellDoesNotImportDocker(t *testing.T) {
	err := filepath.WalkDir("..", func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			if path == ".." {
				return nil
			}
			if strings.HasPrefix(entry.Name(), ".") || entry.Name() == "vendor" {
				return filepath.SkipDir
			}
			// CI checks Stack out inside the Shell directory.
			if _, err := os.Stat(filepath.Join(path, "go.mod")); err == nil {
				return filepath.SkipDir
			}
			return nil
		}
		if filepath.Ext(path) != ".go" {
			return nil
		}
		source, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.ImportsOnly)
		if err != nil {
			return err
		}
		for _, current := range source.Imports {
			name, err := strconv.Unquote(current.Path.Value)
			if err != nil {
				return err
			}
			if strings.HasPrefix(name, "github.com/docker/") || strings.HasPrefix(name, "github.com/moby/") {
				t.Errorf("%s imports %s directly; use Stack instead", path, name)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
