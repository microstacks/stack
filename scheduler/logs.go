// Copyright 2026 Infranet Technologies, PBC
// Author: Ashish Thakwani
// SPDX-License-Identifier: BUSL-1.1
// Change Date: Four years after first public distribution of this version under BUSL-1.1.
// Change License: MPL-2.0 (see LICENSE).

package scheduler

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
	"sync"

	"github.com/docker/docker/api/types/container"
	"github.com/docker/docker/pkg/stdcopy"
	"github.com/microstacks/stack/block"
	"github.com/microstacks/stack/vector"
)

// Line is one decoded log line. Label is set when several vectors are selected.
type Line struct {
	Label, Message string
}

// Stream selects vector logs and delivers decoded lines serially to Output.
type Stream struct {
	Selection
	Context            context.Context
	Tail               int
	Follow, Timestamps bool
	Output             func(Line)
}

// Logs reads or follows the selected vectors' logs.
func Logs(stream Stream) error {
	if stream.Output == nil {
		return errors.New("log receiver is required")
	}
	client, err := vector.Client(stream.Endpoint)
	if err != nil {
		return err
	}
	defer client.Close()
	ctx := stream.Context
	if ctx == nil {
		ctx = context.Background()
	}
	current, path, index, err := vector.ParseTarget(ctx, client, stream.Address)
	if err != nil {
		return err
	}
	instances, err := current.List()
	if err != nil {
		return err
	}
	instances = choose(instances, current.Name, stream.Address, path, index, stream.Recursive)
	if len(instances) == 0 {
		return fmt.Errorf("no vectors match %s", stream.Address)
	}
	var lock sync.Mutex
	reader := streamer{
		ctx:        ctx,
		logs:       client.ServiceLogs,
		timestamps: stream.Timestamps,
		prefix:     len(instances) > 1,
		tail:       stream.Tail,
		output:     stream.Output,
		lock:       &lock,
	}
	if stream.Follow {
		return reader.stream(instances)
	}
	for _, instance := range instances {
		if err := reader.read(instance); err != nil {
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

type reader func(context.Context, string, container.LogsOptions) (io.ReadCloser, error)

type streamer struct {
	ctx        context.Context
	logs       reader
	timestamps bool
	prefix     bool
	tail       int
	follow     bool
	output     func(Line)
	lock       *sync.Mutex
}

func (current streamer) stream(vectors []vector.Instance) error {
	var group sync.WaitGroup
	errs := make(chan error, len(vectors))
	ctx, cancel := context.WithCancel(current.ctx)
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

func (current streamer) read(item vector.Instance) error {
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
	stdout := &writer{label: label, output: current.output, lock: current.lock}
	stderr := &writer{label: label, output: current.output, lock: current.lock}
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
	output func(Line)
	lock   *sync.Mutex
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
	writer.lock.Lock()
	defer writer.lock.Unlock()
	writer.output(Line{Label: writer.label, Message: line})
}
