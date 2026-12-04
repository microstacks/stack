// Copyright 2026 Infranet Technologies, PBC
// Author: Ashish Thakwani
// SPDX-License-Identifier: BUSL-1.1
// Change Date: Four years after first public distribution of this version under BUSL-1.1.
// Change License: MPL-2.0 (see LICENSE).

package docker

import (
	"context"
	"fmt"
	"net"
	"os"
	"strings"

	engine "github.com/docker/docker/client"
	"github.com/microstacks/stack/block"
)

// Client configures a Docker client without checking connectivity.
func Client(endpoint string) (*engine.Client, error) {
	options := []engine.Opt{engine.WithAPIVersionNegotiation()}
	if endpoint == "" || endpoint == "localhost" {
		options = append(options, engine.FromEnv)
	} else {
		options = append(options, engine.WithHost(endpoint))
	}
	return engine.NewClientWithOpts(options...)
}

// Connect opens the Docker Swarm manager used by a Microstacks runtime.
func Connect(endpoint string) (Docker, error) {
	client, err := Client(endpoint)
	if err != nil {
		return Docker{}, fmt.Errorf("connect to Docker: %w", err)
	}
	if _, err := client.Ping(context.Background()); err != nil {
		client.Close()
		return Docker{}, fmt.Errorf("connect to Docker: %w", err)
	}
	return Docker{backend: client}, nil
}

// Close releases the Docker API connection.
func (client Docker) Close() error {
	if client.backend == nil {
		return nil
	}
	return client.backend.Close()
}

func resource(instance block.Block) string {
	spec := instance.Inspect()
	if spec.Path == "" || spec.Network == "" || spec.Image.String() == "" {
		return spec.Hash
	}
	return block.MD5(spec.Path + spec.Network + spec.Image.String())
}

func setting(envs []block.Env, key string) string {
	for _, env := range envs {
		if env.Key == key {
			return strings.TrimSpace(env.Value)
		}
	}
	return ""
}

// manager returns the address that runtime processes use to observe the local
// Swarm manager. The VM exposes its guest manager at 10.45.0.1; native Linux
// installations use the manager's advertised address.
func (client Docker) manager() (string, error) {
	if client.backend == nil {
		return "", fmt.Errorf("Docker client is not initialized")
	}
	if configured := strings.TrimSpace(os.Getenv(SWARM)); configured != "" {
		return configured, nil
	}
	if host := client.backend.DaemonHost(); strings.Contains(host, "127.0.6.7:1983") {
		return "tcp://10.45.0.1:1983", nil
	}
	info, err := client.backend.Info(context.Background())
	if err != nil {
		return "", fmt.Errorf("inspect Docker manager: %w", err)
	}
	if host := client.backend.DaemonHost(); info.Swarm.Nodes == 1 && host == "unix://"+SOCKET {
		return "unix://" + SOCKET, nil
	}
	address := strings.TrimSpace(info.Swarm.NodeAddr)
	if address == "" {
		return "", fmt.Errorf("Docker Swarm has no manager address")
	}
	return "tcp://" + net.JoinHostPort(address, "2375"), nil
}
