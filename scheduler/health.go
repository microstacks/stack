// Copyright 2026 Infranet Technologies, PBC
// Author: Ashish Thakwani
// SPDX-License-Identifier: BUSL-1.1
// Change Date: Four years after first public distribution of this version under BUSL-1.1.
// Change License: MPL-2.0 (see LICENSE).

package scheduler

import (
	"context"
	"errors"
	"time"

	"github.com/docker/docker/api/types/swarm"
	backend "github.com/docker/docker/client"
	"github.com/microstacks/stack/vector"
)

// Health describes whether the configured runtime can manage Vector Maps.
type Health struct {
	Runtime, Endpoint, Status string
}

// Probe checks the configured manager and preserves its endpoint on failure.
func Probe(endpoint string) (Health, error) {
	result := Health{Runtime: "docker", Endpoint: endpoint, Status: "unavailable"}
	if result.Endpoint == "" {
		result.Endpoint = backend.DefaultDockerHost
	}
	client, err := vector.Client(endpoint)
	if err != nil {
		return result, err
	}
	defer client.Close()
	result.Endpoint = client.DaemonHost()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	status, err := client.Info(ctx)
	if err != nil {
		return result, err
	}
	if status.Swarm.LocalNodeState != swarm.LocalNodeStateActive || !status.Swarm.ControlAvailable {
		result.Status = "not ready"
		return result, errors.New("the Docker API is reachable but this node is not an active Swarm manager")
	}
	result.Status = "healthy"
	return result, nil
}

// Prepare starts the runtime support on an existing native Docker manager.
func Prepare(endpoint string) error {
	client, err := vector.Client(endpoint)
	if err != nil {
		return err
	}
	defer client.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	return (vector.Placement{Context: ctx, Manager: client}).Prepare()
}
