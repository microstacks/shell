// Copyright 2026 Infranet Technologies, PBC
// SPDX-License-Identifier: BUSL-1.1

package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

func wslArgs(distro string, args []string) []string {
	return append([]string{"--distribution", distro, "--user", "root", "--exec", "/usr/local/bin/stack"}, args...)
}

func run() error {
	executable, err := os.Executable()
	if err != nil {
		return err
	}
	config, err := os.ReadFile(filepath.Join(filepath.Dir(executable), "distro.txt"))
	if err != nil {
		return fmt.Errorf("read Ubuntu configuration (rerun the Microstacks installer): %w", err)
	}
	distro := strings.TrimSpace(string(config))
	if distro == "" || strings.ContainsAny(distro, "\r\n\x00") || strings.HasPrefix(distro, "-") {
		return errors.New("invalid Ubuntu configuration; rerun the Microstacks installer")
	}
	root := os.Getenv("SystemRoot")
	if root == "" {
		return errors.New("SystemRoot is not set")
	}
	cmd := exec.Command(filepath.Join(root, "System32", "wsl.exe"), wslArgs(distro, os.Args[1:])...)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	return cmd.Run()
}

func main() {
	if err := run(); err != nil {
		var exit *exec.ExitError
		if errors.As(err, &exit) {
			os.Exit(exit.ExitCode())
		}
		fmt.Fprintln(os.Stderr, "Microstacks:", err)
		os.Exit(1)
	}
}
