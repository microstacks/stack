// Copyright 2026 Infranet Technologies, PBC
// Author: Ashish Thakwani
// SPDX-License-Identifier: BUSL-1.1
// Change Date: Four years after first public distribution of this version under BUSL-1.1.
// Change License: MPL-2.0 (see LICENSE).

package scheduler

import (
	"bytes"
	"context"
	"io"
	"slices"
	"sync"
	"testing"

	"github.com/docker/docker/api/types/container"
	swarmtypes "github.com/docker/docker/api/types/swarm"
	"github.com/docker/docker/pkg/stdcopy"
	"github.com/microstacks/stack/block"
	"github.com/microstacks/stack/vector"
)

func TestLogsSelectVectorMap(t *testing.T) {
	vectors := logFixtures()
	selected := choose(vectors, "site.example", "site.example", "", 1, false)
	assertLogs(t, selected, "/", 1)
}

func TestLogsSelectVectorMapRecursively(t *testing.T) {
	selected := choose(logFixtures(), "site.example", "site.example", "", 1, true)
	if len(selected) != 5 {
		t.Fatalf("selected %d vectors, want 5", len(selected))
	}
}

func TestLogsSelectVectorPath(t *testing.T) {
	selected := choose(logFixtures(), "site.example", "site.example/api", "/api", 0, false)
	if len(selected) != 2 {
		t.Fatalf("selected %d vectors, want 2", len(selected))
	}
	assertLogs(t, selected[:1], "/api", 1)
	assertLogs(t, selected[1:], "/api", 2)
}

func TestLogsSelectRootPathExcludesRouter(t *testing.T) {
	selected := choose(logFixtures(), "site.example", "site.example/", "/", 0, false)
	assertLogs(t, selected, "/", 1)
	if selected[0].Type != block.COMPONENT {
		t.Fatalf("selected type %q, want %q", selected[0].Type, block.COMPONENT)
	}
}

func TestLogsSelectVectorPathRecursively(t *testing.T) {
	selected := choose(logFixtures(), "site.example", "site.example/api", "/api", 0, true)
	if len(selected) != 3 {
		t.Fatalf("selected %d vectors, want 3", len(selected))
	}
}

func TestLogsSelectVector(t *testing.T) {
	selected := choose(logFixtures(), "site.example", "site.example/api/2", "/api", 2, false)
	assertLogs(t, selected, "/api", 2)
}

func TestLogsUsesVectorService(t *testing.T) {
	var service string
	var options container.LogsOptions
	var output sync.Mutex
	current := streamer{
		ctx: context.Background(),
		logs: func(_ context.Context, id string, current container.LogsOptions) (io.ReadCloser, error) {
			service = id
			options = current
			return io.NopCloser(bytes.NewReader(nil)), nil
		},
		timestamps: true,
		tail:       25,
		lock:       &output,
	}
	if err := current.read(logFixtures()[2]); err != nil {
		t.Fatal(err)
	}
	if service != "api-1" {
		t.Fatalf("service = %q, want api-1", service)
	}
	if !options.ShowStdout || !options.ShowStderr || !options.Timestamps || options.Follow || options.Tail != "25" {
		t.Fatalf("options = %#v", options)
	}
}

func TestLogsDecodesOutputAndPreservesFollow(t *testing.T) {
	var raw bytes.Buffer
	if _, err := stdcopy.NewStdWriter(&raw, stdcopy.Stdout).Write([]byte("normal\n")); err != nil {
		t.Fatal(err)
	}
	if _, err := stdcopy.NewStdWriter(&raw, stdcopy.Stderr).Write([]byte("trailing warning")); err != nil {
		t.Fatal(err)
	}
	var output []Line
	var lock sync.Mutex
	current := streamer{
		ctx: context.Background(), prefix: true, tail: -1, lock: &lock,
		output: func(line Line) { output = append(output, line) },
		logs: func(_ context.Context, id string, options container.LogsOptions) (io.ReadCloser, error) {
			if id != "api-1" || !options.Follow || options.Tail != "all" {
				t.Errorf("service = %q, options = %#v", id, options)
			}
			return io.NopCloser(&raw), nil
		},
	}
	if err := current.stream(logFixtures()[2:3]); err != nil {
		t.Fatal(err)
	}
	want := []Line{{Label: "site.example/api/1", Message: "normal"}, {Label: "site.example/api/1", Message: "trailing warning"}}
	if !slices.Equal(output, want) {
		t.Fatalf("output = %+v, want %+v", output, want)
	}
}

func logFixtures() []vector.Instance {
	return []vector.Instance{
		{Service: swarmtypes.Service{ID: "router"}, Map: "site.example", Path: "/", Type: block.ROUTER, Index: 1},
		{Service: swarmtypes.Service{ID: "root"}, Map: "site.example", Path: "/", Type: block.COMPONENT, Index: 1},
		{Service: swarmtypes.Service{ID: "api-1"}, Map: "site.example", Path: "/api", Type: block.SERVICE, Index: 1},
		{Service: swarmtypes.Service{ID: "api-2"}, Map: "site.example", Path: "/api", Type: block.SERVICE, Index: 2},
		{Service: swarmtypes.Service{ID: "worker"}, Map: "site.example", Path: "/api/worker", Type: block.SERVICE, Index: 1},
	}
}

func assertLogs(t *testing.T, vectors []vector.Instance, path string, index int) {
	t.Helper()
	if len(vectors) != 1 || vectors[0].Path != path || vectors[0].Index != index {
		t.Fatalf("vectors = %#v, want path %q index %d", vectors, path, index)
	}
}
