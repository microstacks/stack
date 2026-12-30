// Copyright 2026 Infranet Technologies, PBC
// Author: Ashish Thakwani
// SPDX-License-Identifier: BUSL-1.1
// Change Date: Four years after first public distribution of this version under BUSL-1.1.
// Change License: MPL-2.0 (see LICENSE).

// Package scheduler stages and deploys filesystem Block Stacks on Docker Swarm.
package scheduler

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

// Scheduler owns the Docker clients used to stage and start Vector Maps.
type Scheduler struct {
	context   context.Context
	manager   *dockerclient.Client
	projector stackdocker.Docker
}

// Map is a staged Vector Map. Deploy starts its vectors.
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

// Connect opens a Docker Swarm manager. An empty endpoint uses DOCKER_HOST or
// the platform default Docker socket.
func Connect(endpoint string, options ...Connection) (Scheduler, error) {
	settings := connection{context: context.Background()}
	for _, option := range options {
		option(&settings)
	}
	manager, err := vector.Client(endpoint)
	if err != nil {
		return Scheduler{}, err
	}
	if _, err := manager.Ping(settings.context); err != nil {
		manager.Close()
		return Scheduler{}, fmt.Errorf("connect to Docker: %w", err)
	}
	projector, err := stackdocker.Connect(endpoint)
	if err != nil {
		manager.Close()
		return Scheduler{}, err
	}
	return Scheduler{context: settings.context, manager: manager, projector: projector}, nil
}

// Close releases the Docker API clients.
func (current Scheduler) Close() error {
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
	name     string
	address  string
	domain   string
	endpoint string
}

func (settings request) identity() string {
	if settings.name != "" {
		return settings.name
	}
	return settings.domain
}

type placement struct {
	node string
}

// Placement configures where a staged Vector Map is started.
type Placement func(*placement)

// Node selects a Swarm node by ID, hostname, or node IP.
func Node(value string) Placement {
	return func(current *placement) { current.node = strings.TrimSpace(value) }
}

// Option configures Vector Map staging.
type Option func(*request)

// Name overrides the default Vector Map name.
func Name(value string) Option {
	return func(current *request) { current.name = strings.TrimSpace(value) }
}

// Address sets the requested ingress address. Use 0.0.0.0 without Domain to bind all IPv4 interfaces.
func Address(value string) Option {
	return func(current *request) { current.address = strings.TrimSpace(value) }
}

// Domain sets the DNS name published for the router and the default Vector Map name.
func Domain(value string) Option {
	return func(current *request) { current.domain = strings.TrimSpace(value) }
}

// Endpoint records the manager API endpoint in Vector Map metadata.
func Endpoint(value string) Option {
	return func(current *request) { current.endpoint = strings.TrimSpace(value) }
}

// Stage creates a Vector Map without starting its vectors.
func (current Scheduler) Stage(source hub.Stack, options ...Option) (Map, error) {
	if strings.TrimSpace(source.Name) == "" {
		return Map{}, fmt.Errorf("Block Stack is required")
	}
	var settings request
	for _, option := range options {
		option(&settings)
	}
	projected, err := current.project(source, true)
	if err != nil {
		return Map{}, err
	}
	mapping, err := (vector.Deployment{
		Context: current.context,
		Client:  current.manager,
		Control: source.Name,
		Name:    settings.identity(),
		Address: settings.address,
		DNS:     settings.domain,
		Runtime: "docker",
		Host:    settings.endpoint,
	}).Stage(projected)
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

// Scale adds one staged vector at a path using its filesystem Block Stack.
func (current Scheduler) Scale(target string, sources ...hub.Stack) error {
	if len(sources) != 1 || strings.TrimSpace(sources[0].Name) == "" {
		return fmt.Errorf("Block Stack is required")
	}
	projected, err := current.project(sources[0], true)
	if err != nil {
		return err
	}
	return vector.Scale(current.context, current.manager, target, projected.Blocks...)
}

// Project compares one Vector Map with its filesystem Block Stack.
func (current Scheduler) Project(mapping vector.Map, sources ...hub.Stack) ([]vector.Projection, error) {
	if len(sources) != 1 || strings.TrimSpace(sources[0].Name) == "" {
		return nil, fmt.Errorf("Block Stack is required")
	}
	projected, err := current.project(sources[0], false)
	if err != nil {
		return nil, err
	}
	return (vector.Model{
		Context: current.context,
		Client:  current.manager,
		Map:     mapping,
		Sources: projected.Blocks,
	}).Project()
}

// Upgrade reconciles one vector target with its filesystem Block Stack.
func (current Scheduler) Upgrade(target string, sources ...hub.Stack) error {
	if len(sources) != 1 || strings.TrimSpace(sources[0].Name) == "" {
		return fmt.Errorf("Block Stack is required")
	}
	projected, err := current.project(sources[0], true)
	if err != nil {
		return err
	}
	catalog := vector.Catalog{sources[0].Name: projected}
	return vector.Upgrade(current.context, current.manager, &catalog, target)
}

func (current Scheduler) project(source hub.Stack, prepareConfigs bool) (vector.Stack, error) {
	projected := vector.Stack{Location: source.Location}
	for _, instance := range source.Blocks {
		spec, err := current.projector.Spec(instance)
		if err != nil {
			return vector.Stack{}, err
		}
		if prepareConfigs {
			if err := current.projector.PrepareConfigs(current.context, instance, &spec); err != nil {
				return vector.Stack{}, err
			}
		}
		projected.Blocks = append(projected.Blocks, swarmtypes.Service{
			ID: instance.Inspect().Hash, Spec: spec,
		})
	}
	return projected, nil
}

// Snap places and starts the selected vectors.
func Snap(target Selection, options ...Placement) error {
	settings := placement{}
	for _, option := range options {
		option(&settings)
	}
	manager, err := vector.Client(target.Endpoint)
	if err != nil {
		return err
	}
	defer manager.Close()
	return (vector.Placement{
		Context: context.Background(), Manager: manager, Address: target.Address,
		Node: settings.node, Recursive: target.Recursive,
	}).Snap()
}

// Deploy starts every staged vector on one Docker Swarm node.
func (current Scheduler) Deploy(mapping Map, options ...Placement) error {
	settings := placement{}
	for _, option := range options {
		option(&settings)
	}
	return mapping.docker.Deploy(settings.node)
}

// Maps lists Vector Maps on the connected manager.
func (current Scheduler) Maps() (vector.Maps, error) {
	return vector.List(current.context, current.manager)
}
