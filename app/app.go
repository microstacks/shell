// Copyright 2026 Infranet Technologies, PBC
// Author: Ashish Thakwani
// SPDX-License-Identifier: BUSL-1.1
// Change Date: Four years after first public distribution of this version under BUSL-1.1.
// Change License: MPL-2.0 (see LICENSE).

package app

import (
	"fmt"
	"log"
	"os"

	"github.com/microstacks/shell/deploy"
	"github.com/microstacks/shell/diff"
	"github.com/microstacks/shell/info"
	"github.com/microstacks/shell/initialize"
	"github.com/microstacks/shell/inspect"
	"github.com/microstacks/shell/kill"
	"github.com/microstacks/shell/logs"
	"github.com/microstacks/shell/ls"
	"github.com/microstacks/shell/mount"
	"github.com/microstacks/shell/ps"
	"github.com/microstacks/shell/rm"
	"github.com/microstacks/shell/scale"
	"github.com/microstacks/shell/snap"
	"github.com/microstacks/shell/update"
	"github.com/microstacks/shell/upgrade"
	"github.com/microstacks/shell/version"
	"github.com/urfave/cli"
)

func App() *cli.App {
	cli.AppHelpTemplate = help

	app := cli.NewApp()
	app.Name = "Microstacks"
	app.Version = version.FullVersion()
	app.Author = "Ashish Thakwani"
	app.Email = "root@microstacks.com"
	app.Usage = "Stack Management System"
	app.HideHelp = true
	app.Flags = []cli.Flag{
		cli.BoolFlag{
			Name:  "dump, D",
			Usage: "Enable block dumps",
		},
		cli.BoolFlag{
			Name:  "debug, d",
			Usage: "Enable debug logging",
		},
	}

	app.Commands = []cli.Command{
		group(initialize.Cmd, "Block Stack"),
		group(deploy.Cmd, "Vector Map"),
		group(mount.Cmd, "Block Stack"),
		group(mount.ImportCmd, "Block Stack"),
		group(scale.Cmd, "Vector Map"),
		group(snap.Cmd, "Vector Map"),
		group(upgrade.Cmd, "Vector Map"),
		group(ls.Cmd, "Block Stack"),
		group(inspect.Cmd, "Block Stack"),
		group(diff.Cmd, "Vector Map"),
		group(update.Cmd, "Block Stack"),
		group(rm.Cmd, "Block Stack"),
		group(ps.Cmd, "Vector Map"),
		group(kill.Cmd, "Vector Map"),
		group(logs.Cmd, "Vector Map"),
		group(info.Cmd, "Runtime"),
	}

	app.Before = func(context *cli.Context) error {
		if context.Bool("D") {
			os.Setenv("DUMP", "true")
			log.SetOutput(os.Stderr)
		}

		if context.Bool("d") {
			os.Setenv("DEBUG", "true")
			log.SetOutput(os.Stderr)
		}

		return nil
	}

	app.Action = func(context *cli.Context) error {
		if len(context.Args()) == 0 {
			cli.ShowAppHelp(context)
			fmt.Println("\nRun 'stack COMMAND --help' for command details.")
			fmt.Println("Error: no command specified")
			return cli.NewExitError("", 1)
		}
		return cli.NewExitError(fmt.Sprintf("unknown command: %s", context.Args().Get(0)), 1)
	}

	return app
}

func group(command cli.Command, category string) cli.Command {
	command.Category = category
	return command
}

const help = `NAME:
   {{.Name}}{{if .Usage}} - {{.Usage}}{{end}}

USAGE:
   {{if .UsageText}}{{.UsageText}}{{else}}{{.HelpName}} {{if .VisibleFlags}}[global options]{{end}}{{if .Commands}} command [command options]{{end}} {{if .ArgsUsage}}{{.ArgsUsage}}{{else}}[arguments...]{{end}}{{end}}{{if .Version}}{{if not .HideVersion}}

VERSION:
   {{.Version}}{{end}}{{end}}{{if len .Authors}}

AUTHOR{{with $length := len .Authors}}{{if ne 1 $length}}S{{end}}{{end}}:
   {{range $index, $author := .Authors}}{{if $index}}
   {{end}}{{$author}}{{end}}{{end}}{{if .VisibleCommands}}

COMMANDS:

   Block Stack:{{range .VisibleCommands}}{{if eq .Category "Block Stack"}}
     {{join .Names ", "}}{{"\t"}}{{.Usage}}{{end}}{{end}}

   Vector Map:{{range .VisibleCommands}}{{if eq .Category "Vector Map"}}
     {{join .Names ", "}}{{"\t"}}{{.Usage}}{{end}}{{end}}

   Runtime:{{range .VisibleCommands}}{{if eq .Category "Runtime"}}
     {{join .Names ", "}}{{"\t"}}{{.Usage}}{{end}}{{end}}{{end}}{{if .VisibleFlags}}

GLOBAL OPTIONS:
   {{range $index, $option := .VisibleFlags}}{{if $index}}
   {{end}}{{$option}}{{end}}{{end}}
`
