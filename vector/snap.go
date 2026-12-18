// Copyright 2026 Infranet Technologies, PBC
// Author: Ashish Thakwani
// SPDX-License-Identifier: BUSL-1.1
// Change Date: Four years after first public distribution of this version under BUSL-1.1.
// Change License: MPL-2.0 (see LICENSE).

package vector

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/docker/docker/api/types"
	"github.com/docker/docker/api/types/filters"
	swarmtypes "github.com/docker/docker/api/types/swarm"
	dockerclient "github.com/docker/docker/client"
	"github.com/microstacks/stack/block"
	"github.com/microstacks/stack/docker"
)

type Placement struct {
	Context   context.Context
	Manager   *dockerclient.Client
	Address   string
	Node      string
	Recursive bool
}

func (current Placement) Snap() error {
	mapping, path, index, err := ParseTarget(current.Context, current.Manager, current.Address)
	if err != nil {
		return err
	}
	vectors, err := mapping.List()
	if err != nil {
		return err
	}
	selected := choose(vectors, mapping.Name, current.Address, path, index, current.Recursive)
	selected = pending(selected)
	if len(selected) == 0 {
		return fmt.Errorf("no staged vectors match %s", current.Address)
	}
	cluster := nodes{context: current.Context, manager: current.Manager}
	node, err := cluster.find(current.Node)
	if err != nil {
		return err
	}
	target, closeTarget, err := cluster.connect(node, current.Node)
	if err != nil {
		return err
	}
	if closeTarget {
		defer target.Close()
	}
	discovery, err := managerDNS(current.Context, current.Manager)
	if err != nil {
		return err
	}
	// Start discovery even if the router is staged and no vector runs on the manager.
	if err := prepare(current.Context, current.Manager, "unix://"+docker.SOCKET, discovery); err != nil {
		return fmt.Errorf("prepare Swarm discovery manager: %w", err)
	}
	resolver := discovery.resolver()
	if closeTarget {
		worker, err := discovery.worker(current.Context, target)
		if err != nil {
			return err
		}
		if err := prepare(current.Context, target, swarm(selected[0].Service), worker); err != nil {
			return fmt.Errorf("prepare Swarm node %s: %w", node.Description.Hostname, err)
		}
		if worker.bridge != "" {
			resolver = worker.resolver()
		}
	}
	for _, vector := range selected {
		if _, err := vector.place(target, node.ID, resolver); err != nil {
			return err
		}
		fmt.Printf("Vector snapped: %s -> %s\n", VectorAddress(vector.Map, vector.Path, vector.Type, vector.Index), node.ID)
	}
	return nil
}

func pending(vectors []Instance) []Instance {
	var selected []Instance
	for _, current := range vectors {
		mode := current.Service.Spec.Mode.Replicated
		if mode != nil && mode.Replicas != nil && *mode.Replicas == 0 {
			selected = append(selected, current)
		}
	}
	return selected
}

func choose(vectors []Instance, mapName, address, path string, index int, recursive bool) []Instance {
	var selected []Instance
	for _, current := range vectors {
		if address == mapName {
			if recursive || current.Type == block.GATEWAY || current.Type == block.ROUTER {
				selected = append(selected, current)
			}
			continue
		}
		if index > 0 {
			if current.Path == path && current.Index == index {
				selected = append(selected, current)
			}
			continue
		}
		if recursive && within(current.Path, path) {
			selected = append(selected, current)
		}
	}
	return selected
}

func within(source, target string) bool {
	if source == target {
		return true
	}
	return target == "/" || strings.HasPrefix(source, strings.TrimRight(target, "/")+"/")
}

func (current Instance) Snap(properties ...Property) (Vector, error) {
	if current.client == nil {
		return nil, fmt.Errorf("vector %s has no runtime client", current.Service.ID)
	}
	ctx := current.ctx
	if ctx == nil {
		ctx = context.Background()
	}
	target, err := local(ctx, current.client)
	if err != nil {
		return nil, err
	}
	discovery, err := managerDNS(ctx, current.client)
	if err != nil {
		return nil, err
	}
	if err := prepare(ctx, current.client, "unix://"+docker.SOCKET, discovery); err != nil {
		return nil, err
	}
	return current.place(current.client, target.ID, discovery.resolver(), properties...)
}

func (current Instance) place(target *dockerclient.Client, node, discovery string, properties ...Property) (Vector, error) {
	ctx := current.ctx
	if ctx == nil {
		ctx = context.Background()
	}
	if current.client == nil {
		return nil, fmt.Errorf("vector %s has no runtime client", current.Service.ID)
	}
	service, _, err := current.client.ServiceInspectWithRaw(ctx, current.Service.ID, types.ServiceInspectOptions{})
	if err != nil {
		return nil, err
	}
	if service.Spec.Mode.Replicated != nil && service.Spec.Mode.Replicated.Replicas != nil && *service.Spec.Mode.Replicated.Replicas == 1 {
		return nil, fmt.Errorf("vector %s is already snapped", VectorAddress(current.Map, current.Path, current.Type, current.Index))
	}
	image := service.Spec.TaskTemplate.ContainerSpec.Image
	if image != "" {
		if err := ensure(ctx, target, image); err != nil {
			return nil, err
		}
	}
	if service.Spec.TaskTemplate.Placement == nil {
		service.Spec.TaskTemplate.Placement = &swarmtypes.Placement{}
	}
	setManagerDNS(service.Spec.TaskTemplate.ContainerSpec, discovery)
	spec := service.Spec.TaskTemplate.ContainerSpec
	spec.Mounts = hostEdgeMounts(spec.Mounts, gateway(current.Type) && !linked(service.Spec.Labels) && windowsEdge(target))
	service.Spec.TaskTemplate.Placement.Constraints = []string{"node.id==" + node}
	replicas := uint64(1)
	service.Spec.Mode.Replicated = &swarmtypes.ReplicatedService{Replicas: &replicas}
	if _, err := current.client.ServiceUpdate(ctx, service.ID, service.Version, service.Spec, types.ServiceUpdateOptions{}); err != nil {
		return nil, fmt.Errorf("snap vector: %w", err)
	}
	if err := await(ctx, current.client, service.ID); err != nil {
		return nil, err
	}
	service, _, err = current.client.ServiceInspectWithRaw(ctx, service.ID, types.ServiceInspectOptions{})
	if err != nil {
		return nil, err
	}
	current.Service = service
	current.Vector = observe(ctx, current.client, service)
	var result Vector = current
	for _, property := range properties {
		result, err = property.Apply(result)
		if err != nil {
			return nil, fmt.Errorf("apply vector property: %w", err)
		}
	}
	return result, nil
}

func ensure(ctx context.Context, target images, image string) error {
	fmt.Printf("Ensuring image on target node: %s\n", image)
	if err := Pull(ctx, target, image); err != nil {
		if _, _, cached := target.ImageInspectWithRaw(ctx, image); cached == nil {
			fmt.Printf("Using target-local image after pull failed: %s\n", image)
			return nil
		}
		return fmt.Errorf("pull %s on node: %w", image, err)
	}
	return nil
}

func local(ctx context.Context, client *dockerclient.Client) (swarmtypes.Node, error) {
	info, err := client.Info(ctx)
	if err != nil {
		return swarmtypes.Node{}, fmt.Errorf("inspect Docker runtime: %w", err)
	}
	if !info.Swarm.ControlAvailable || info.Swarm.NodeID == "" {
		return swarmtypes.Node{}, fmt.Errorf("Docker runtime is not a Swarm manager")
	}
	node, _, err := client.NodeInspectWithRaw(ctx, info.Swarm.NodeID)
	if err != nil {
		return swarmtypes.Node{}, fmt.Errorf("inspect local Swarm node: %w", err)
	}
	if node.Status.State != swarmtypes.NodeStateReady {
		return swarmtypes.Node{}, fmt.Errorf("local Swarm node is %s", node.Status.State)
	}
	return node, nil
}

func await(ctx context.Context, client interface {
	TaskList(context.Context, types.TaskListOptions) ([]swarmtypes.Task, error)
}, service string) error {
	deadline := time.Now().Add(2 * time.Minute)
	for time.Now().Before(deadline) {
		filter := filters.NewArgs()
		filter.Add("service", service)
		tasks, err := client.TaskList(ctx, types.TaskListOptions{Filters: filter})
		if err != nil {
			return err
		}
		if ready, err := settled(tasks); ready || err != nil {
			return err
		}
		time.Sleep(250 * time.Millisecond)
	}
	return fmt.Errorf("vector service %s did not start before timeout", service)
}

func settled(tasks []swarmtypes.Task) (bool, error) {
	for _, task := range tasks {
		if task.DesiredState == swarmtypes.TaskStateRunning && task.Status.State == swarmtypes.TaskStateRunning {
			return true, nil
		}
	}
	for _, task := range tasks {
		if task.DesiredState != swarmtypes.TaskStateRunning {
			continue
		}
		switch task.Status.State {
		case swarmtypes.TaskStateFailed, swarmtypes.TaskStateRejected:
			return false, fmt.Errorf("vector task failed: %s", task.Status.Err)
		}
	}
	return false, nil
}
