// Copyright 2026 Infranet Technologies, PBC
// Author: Ashish Thakwani
// SPDX-License-Identifier: BUSL-1.1
// Change Date: Four years after first public distribution of this version under BUSL-1.1.
// Change License: MPL-2.0 (see LICENSE).

package vector

import (
	"bufio"
	"bytes"
	"context"
	"sort"
	"strings"

	"github.com/docker/docker/api/types"
	"github.com/docker/docker/api/types/container"
	"github.com/docker/docker/api/types/filters"
	swarmtypes "github.com/docker/docker/api/types/swarm"
	dockerclient "github.com/docker/docker/client"
	"github.com/docker/docker/pkg/stdcopy"
)

func observe(ctx context.Context, client *dockerclient.Client, service swarmtypes.Service) Vector {
	properties := []Property{
		Created(service.Meta.CreatedAt),
		Status("staged"),
		Subscribe(func() ([]Log, error) {
			return entries(context.Background(), client, service.ID)
		}),
	}
	filter := filters.NewArgs()
	filter.Add("service", service.ID)
	tasks, err := client.TaskList(ctx, types.TaskListOptions{Filters: filter})
	if err != nil {
		current := build(append(properties, Fault(err.Error()))...)
		current.snapshot().failure = err
		return current
	}
	sort.SliceStable(tasks, func(left, right int) bool {
		return tasks[left].Status.Timestamp.After(tasks[right].Status.Timestamp)
	})
	for _, task := range tasks {
		if task.DesiredState == swarmtypes.TaskStateShutdown ||
			task.Status.State == swarmtypes.TaskStateShutdown ||
			task.Status.State == swarmtypes.TaskStateComplete {
			continue
		}
		properties = append(properties,
			Hostname(task.NodeID),
			Status(strings.ToLower(string(task.Status.State))),
			Created(task.Status.Timestamp),
		)
		if task.Status.ContainerStatus != nil {
			properties = append(properties, ID(task.Status.ContainerStatus.ContainerID))
		}
		if task.Status.Err != "" {
			properties = append(properties, Fault(task.Status.Err))
		}
		break
	}
	return build(properties...)
}

func build(properties ...Property) Vector {
	current := New()
	for _, property := range properties {
		var err error
		current, err = property.Apply(current)
		if err != nil {
			return vector{instance: &instance{Error: err.Error()}}
		}
	}
	return current
}

func entries(ctx context.Context, client *dockerclient.Client, service string, tails ...string) ([]Log, error) {
	tail := "100"
	if len(tails) > 0 {
		tail = tails[0]
	}
	reader, err := client.ServiceLogs(ctx, service, container.LogsOptions{
		ShowStdout: true,
		ShowStderr: true,
		Tail:       tail,
		Timestamps: true,
	})
	if err != nil {
		return nil, err
	}
	defer reader.Close()

	var stdout bytes.Buffer
	var stderr bytes.Buffer
	if _, err := stdcopy.StdCopy(&stdout, &stderr, reader); err != nil {
		return nil, err
	}
	logs := append(records("stdout", stdout.String()), records("stderr", stderr.String())...)
	sort.SliceStable(logs, func(left, right int) bool {
		return logs[left].Timestamp < logs[right].Timestamp
	})
	return logs, nil
}

func records(stream string, output string) []Log {
	var logs []Log
	scanner := bufio.NewScanner(strings.NewReader(output))
	for scanner.Scan() {
		line := scanner.Text()
		timestamp, message, found := strings.Cut(line, " ")
		if !found {
			message = timestamp
			timestamp = ""
		}
		logs = append(logs, Log{Timestamp: timestamp, Stream: stream, Message: message})
	}
	return logs
}
