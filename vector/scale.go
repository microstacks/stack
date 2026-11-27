// Copyright 2026 Infranet Technologies, PBC
// Author: Ashish Thakwani
// SPDX-License-Identifier: BUSL-1.1
// Change Date: Four years after first public distribution of this version under BUSL-1.1.
// Change License: MPL-2.0 (see LICENSE).

package vector

import (
	"context"
	"fmt"

	swarmtypes "github.com/docker/docker/api/types/swarm"
	dockerclient "github.com/docker/docker/client"
	"github.com/microstacks/stack/block"
)

func Scale(ctx context.Context, client *dockerclient.Client, target string, desired ...swarmtypes.Service) error {
	current, path, index, err := ParseTarget(ctx, client, target)
	if err != nil {
		return err
	}
	if target == current.Name || index != 0 {
		return fmt.Errorf("scale expects a vector path, got %s", target)
	}
	catalog := catalogue(client, ctx)
	sources := desired
	if len(sources) == 0 {
		stack, err := catalog.stack(current.Control)
		if err != nil {
			return err
		}
		sources, err = catalog.blocks(stack)
		if err != nil {
			return err
		}
	}
	vectors, err := current.List()
	if err != nil {
		return err
	}
	gatewayDNS := mapGatewayDNS(vectors, current.Network)
	current.resolver = gatewayDNS
	current.parents = internalParents(sources)
	current.route = route(sources)
	for _, source := range sources {
		kind := source.Spec.Labels[block.TYPE]
		if gateway(kind) || source.Spec.Labels[block.LINK] != "" || block.Target(source.Spec.Labels) != "" {
			continue
		}
		sourcePath := normalizePath(source.Spec.Labels[block.PATH])
		if sourcePath != path {
			continue
		}
		index := NextIndex(vectors, source.Spec.Labels[block.BLOCK])
		if _, err := current.Stage(source, Slot(index)); err != nil {
			return err
		}
		fmt.Printf("Vector staged: %s\n", VectorAddress(current.Name, sourcePath, kind, index))
		return nil
	}
	return fmt.Errorf("vector path %s not found", target)
}

func mapGatewayDNS(vectors []Instance, network string) string {
	for _, current := range vectors {
		if gateway(current.Type) {
			return GatewayDNS(current.Service, network)
		}
	}
	return ""
}
