// Copyright 2026 Infranet, PBC
// Author: Ashish Thakwani
// SPDX-License-Identifier: BUSL-1.1
// Change Date: Four years after first public distribution of this version under BUSL-1.1.
// Change License: MPL-2.0 (see LICENSE).

// Package runtime projects filesystem Block Stacks into a single Docker host.
package runtime

import (
	"context"
	"fmt"
	"strings"

	swarmtypes "github.com/docker/docker/api/types/swarm"
	dockerclient "github.com/docker/docker/client"
	stackdocker "github.com/microstacks/stack/docker"
	"github.com/microstacks/stack/hub"
	"github.com/microstacks/stack/vector"
)

// Runtime owns the Docker clients used to schedule and start Vector Maps.
type Runtime struct {
	context   context.Context
	manager   *dockerclient.Client
	projector stackdocker.Docker
}

// Map is a scheduled Vector Map. Deploy starts its staged vectors.
type Map struct {
	Name    string
	Control string
	Index   int
	Vectors int
	Address string
	Domain  string
	docker  vector.Map
}

type connection struct {
	context context.Context
}

// Connection configures a Docker runtime connection.
type Connection func(*connection)

// Context sets the context used by Docker operations.
func Context(ctx context.Context) Connection {
	return func(current *connection) {
		if ctx != nil {
			current.context = ctx
		}
	}
}

// Connect opens a single Docker runtime. An empty endpoint uses DOCKER_HOST or
// the platform default Docker socket.
func Connect(endpoint string, options ...Connection) (Runtime, error) {
	settings := connection{context: context.Background()}
	for _, option := range options {
		option(&settings)
	}
	manager, err := vector.Client(endpoint)
	if err != nil {
		return Runtime{}, err
	}
	if _, err := manager.Ping(settings.context); err != nil {
		manager.Close()
		return Runtime{}, fmt.Errorf("connect to Docker: %w", err)
	}
	projector, err := stackdocker.Connect(endpoint)
	if err != nil {
		manager.Close()
		return Runtime{}, err
	}
	return Runtime{context: settings.context, manager: manager, projector: projector}, nil
}

// Close releases the Docker API clients.
func (current Runtime) Close() error {
	var failure error
	if current.manager != nil {
		failure = current.manager.Close()
	}
	if err := current.projector.Close(); failure == nil {
		failure = err
	}
	return failure
}

type request struct {
	name    string
	address string
	domain  string
	manager string
}

// Option configures Vector Map scheduling.
type Option func(*request)

// Name sets the Vector Map name.
func Name(value string) Option {
	return func(current *request) { current.name = strings.TrimSpace(value) }
}

// Address sets the requested ingress address.
func Address(value string) Option {
	return func(current *request) { current.address = strings.TrimSpace(value) }
}

// Domain sets the DNS name published for the router.
func Domain(value string) Option {
	return func(current *request) { current.domain = strings.TrimSpace(value) }
}

// Manager records the manager endpoint in Vector Map metadata.
func Manager(value string) Option {
	return func(current *request) { current.manager = strings.TrimSpace(value) }
}

// Schedule creates a staged Vector Map from one Block Stack.
func (current Runtime) Schedule(source hub.Stack, options ...Option) (Map, error) {
	if strings.TrimSpace(source.Name) == "" {
		return Map{}, fmt.Errorf("Block Stack is required")
	}
	settings := request{address: "0.0.0.0"}
	for _, option := range options {
		option(&settings)
	}
	projected := vector.Stack{Location: source.Location}
	for _, instance := range source.Blocks {
		spec, err := current.projector.Spec(instance)
		if err != nil {
			return Map{}, err
		}
		projected.Blocks = append(projected.Blocks, swarmtypes.Service{
			ID: instance.Inspect().Hash, Spec: spec,
		})
	}
	mapping, err := vector.Schedule(current.context, current.manager, projected, vector.Deployment{
		Control: source.Name,
		Name:    settings.name,
		Address: settings.address,
		DNS:     settings.domain,
		Runtime: "docker",
		Host:    settings.manager,
	})
	if err != nil {
		return Map{}, err
	}
	instances, err := mapping.List()
	if err != nil {
		return Map{}, err
	}
	return Map{
		Name: mapping.Name, Control: mapping.Control, Index: mapping.Index,
		Vectors: len(instances), Address: mapping.Address, Domain: mapping.DNS,
		docker: mapping,
	}, nil
}

// Deploy starts every staged vector on the local Docker node.
func (current Runtime) Deploy(mapping Map) error {
	return vector.Deploy(current.context, current.manager, mapping.docker)
}

// Maps lists Vector Maps scheduled on this runtime.
func (current Runtime) Maps() (vector.Maps, error) {
	return vector.List(current.context, current.manager)
}
