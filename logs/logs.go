// Copyright 2026 Infranet Technologies, PBC
// Author: Ashish Thakwani
// SPDX-License-Identifier: BUSL-1.1
// Change Date: Four years after first public distribution of this version under BUSL-1.1.
// Change License: MPL-2.0 (see LICENSE).

package logs

import (
	stdcontext "context"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
	"sync"

	"github.com/docker/docker/api/types/container"
	"github.com/docker/docker/pkg/stdcopy"
	"github.com/microstacks/shell/engine"
	stackruntime "github.com/microstacks/shell/runtime"
	"github.com/microstacks/stack/block"
	"github.com/microstacks/stack/vector"
	"github.com/urfave/cli"
)

var Cmd = cli.Command{
	Name:      "logs",
	Usage:     "Show vector logs",
	ArgsUsage: "VECTOR-MAP|VECTOR-PATH|VECTOR",
	Action:    action,
	Flags: []cli.Flag{
		cli.BoolFlag{
			Name:  "recurse, r",
			Usage: "Show logs for child vector paths recursively",
		},
		cli.BoolFlag{
			Name:  "follow, f",
			Usage: "Follow log output",
		},
		cli.IntFlag{
			Name:  "tail, n",
			Usage: "Number of trailing lines to show",
			Value: 100,
		},
		cli.BoolFlag{
			Name:  "timestamps, t",
			Usage: "Show timestamps",
		},
	},
	Description: `Logs fetches output from a deployed vector map.

Use 'stack ps -r' to list vector maps, paths, and vectors.

Examples:
  stack logs example.com
  stack logs example.com/api
  stack logs example.com/api/1
  stack logs -r example.com
  stack logs -f example.com/api
  stack logs --timestamps example.com/api/1`,
}

func action(command *cli.Context) error {
	if len(command.Args()) != 1 {
		cli.ShowSubcommandHelp(command)
		return errors.New("invalid args: vector target required")
	}

	target, err := stackruntime.Resolve(command.Args().First())
	if err != nil {
		return err
	}
	url := target.Endpoint.URL()
	client, err := engine.Connect(url)
	if err != nil {
		return err
	}
	defer client.Close()

	ctx := stdcontext.Background()
	address := target.Address()
	current, path, index, err := vector.ParseTarget(ctx, client, address)
	if err != nil {
		return err
	}
	vectors, err := current.List()
	if err != nil {
		return err
	}
	vectors = choose(vectors, current.Name, address, path, index, command.Bool("recurse"))
	if len(vectors) == 0 {
		return fmt.Errorf("no vectors match %s", address)
	}

	var output sync.Mutex
	request := request{
		ctx:        ctx,
		logs:       client.ServiceLogs,
		timestamps: command.Bool("timestamps"),
		prefix:     len(vectors) > 1,
		tail:       command.Int("tail"),
		output:     &output,
	}
	if command.Bool("follow") {
		return request.stream(vectors)
	}
	for _, current := range vectors {
		if err := request.read(current); err != nil {
			return err
		}
	}
	return nil
}

func choose(vectors []vector.Instance, name, address, path string, index int, recursive bool) []vector.Instance {
	var selected []vector.Instance
	for _, current := range vectors {
		if address == name {
			if recursive || current.Type == block.GATEWAY || current.Type == block.ROUTER {
				selected = append(selected, current)
			}
			continue
		}
		if current.Type == block.GATEWAY || current.Type == block.ROUTER {
			continue
		}
		if index > 0 {
			if current.Path == path && current.Index == index {
				selected = append(selected, current)
			}
			continue
		}
		if current.Path == path || recursive && within(current.Path, path) {
			selected = append(selected, current)
		}
	}
	return selected
}

func within(source, target string) bool {
	return target == "/" || strings.HasPrefix(source, strings.TrimRight(target, "/")+"/")
}

type reader func(stdcontext.Context, string, container.LogsOptions) (io.ReadCloser, error)

type request struct {
	ctx        stdcontext.Context
	logs       reader
	timestamps bool
	prefix     bool
	tail       int
	follow     bool
	output     *sync.Mutex
}

func (current request) stream(vectors []vector.Instance) error {
	var group sync.WaitGroup
	errs := make(chan error, len(vectors))
	ctx, cancel := stdcontext.WithCancel(stdcontext.Background())
	defer cancel()
	current.ctx = ctx
	current.follow = true

	for _, item := range vectors {
		group.Add(1)
		go func(item vector.Instance) {
			defer group.Done()
			if err := current.read(item); err != nil {
				errs <- err
				cancel()
			}
		}(item)
	}

	group.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			return err
		}
	}
	return nil
}

func (current request) read(item vector.Instance) error {
	id := item.Service.ID
	if id == "" {
		return errors.New("vector service ID is empty")
	}

	stream, err := current.logs(current.ctx, id, container.LogsOptions{
		ShowStdout: true,
		ShowStderr: true,
		Follow:     current.follow,
		Tail:       limit(current.tail),
		Timestamps: current.timestamps,
	})
	if err != nil {
		return err
	}
	defer stream.Close()

	label := ""
	if current.prefix {
		label = vector.VectorAddress(item.Map, item.Path, item.Type, item.Index)
	}
	stdout := &writer{label: label, output: current.output}
	stderr := &writer{label: label, output: current.output}
	_, err = stdcopy.StdCopy(stdout, stderr, stream)
	stdout.flush()
	stderr.flush()
	return err
}

func limit(tail int) string {
	if tail < 0 {
		return "all"
	}
	return strconv.Itoa(tail)
}

type writer struct {
	label  string
	buffer string
	output *sync.Mutex
}

func (writer *writer) Write(data []byte) (int, error) {
	original := len(data)
	writer.buffer += string(data)

	for {
		index := strings.IndexByte(writer.buffer, '\n')
		if index < 0 {
			return original, nil
		}
		line := writer.buffer[:index]
		writer.buffer = writer.buffer[index+1:]
		writer.println(line)
	}
}

func (writer *writer) flush() {
	if writer.buffer == "" {
		return
	}
	writer.println(writer.buffer)
	writer.buffer = ""
}

func (writer *writer) println(line string) {
	writer.output.Lock()
	defer writer.output.Unlock()
	if writer.label != "" {
		fmt.Printf("[%s] ", writer.label)
	}
	fmt.Println(line)
}
