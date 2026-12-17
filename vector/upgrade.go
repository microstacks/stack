// Copyright 2026 Infranet Technologies, PBC
// Author: Ashish Thakwani
// SPDX-License-Identifier: BUSL-1.1
// Change Date: Four years after first public distribution of this version under BUSL-1.1.
// Change License: MPL-2.0 (see LICENSE).

package vector

import (
	"context"
	"fmt"

	"github.com/docker/docker/api/types"
	swarmtypes "github.com/docker/docker/api/types/swarm"
	dockerclient "github.com/docker/docker/client"
)

func Upgrade(ctx context.Context, client *dockerclient.Client, sources *Catalog, addresses ...string) error {
	for _, address := range addresses {
		current, path, index, err := ParseTarget(ctx, client, address)
		if err != nil {
			return err
		}
		vectors, err := current.List()
		if err != nil {
			return err
		}
		var selected []Instance
		if address == current.Name {
			selected = choose(vectors, current.Name, address, path, index, false)
		} else if index > 0 {
			vector, err := FindVector(vectors, path, index)
			if err != nil {
				return err
			}
			selected = []Instance{vector}
		} else {
			for _, vector := range vectors {
				if vector.Path == path {
					selected = append(selected, vector)
				}
			}
		}
		if len(selected) == 0 {
			return fmt.Errorf("no vectors match %s", address)
		}
		catalog := catalogue(client, ctx)
		desired := []swarmtypes.Service(nil)
		if sources != nil {
			desired = (*sources)[current.Control].Blocks
		}
		if len(desired) == 0 {
			stack, err := catalog.stack(current.Control)
			if err != nil {
				return err
			}
			desired, err = catalog.blocks(stack)
			if err != nil {
				return err
			}
		}
		current.parents = internalParents(desired)
		current.route = route(desired)
		for _, vector := range selected {
			source, err := SourceFor(vector, desired)
			if err != nil {
				return err
			}
			running, _, err := client.ServiceInspectWithRaw(ctx, vector.Service.ID, types.ServiceInspectOptions{})
			if err != nil {
				return err
			}
			desired := current.Spec(source, Slot(vector.Index))
			desired.Annotations.Name = running.Spec.Name
			desired.Mode = running.Spec.Mode
			desired.TaskTemplate.Placement = running.Spec.TaskTemplate.Placement
			desired.TaskTemplate.ForceUpdate = running.Spec.TaskTemplate.ForceUpdate + 1
			if endpoint := envValue(running.Spec.TaskTemplate.ContainerSpec, discoveryEndpoint); endpoint != "" &&
				desired.TaskTemplate.ContainerSpec != nil {
				desired.TaskTemplate.ContainerSpec.Env = setEnv(desired.TaskTemplate.ContainerSpec.Env, discoveryEndpoint, endpoint)
			}
			if _, err := client.ServiceUpdate(ctx, running.ID, running.Version, desired, types.ServiceUpdateOptions{}); err != nil {
				return fmt.Errorf("upgrade %s: %w", address, err)
			}
			fmt.Printf("Vector upgraded: %s\n", VectorAddress(vector.Map, vector.Path, vector.Type, vector.Index))
		}
	}
	return nil
}
