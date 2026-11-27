// Copyright 2026 Infranet Technologies, PBC
// Author: Ashish Thakwani
// SPDX-License-Identifier: BUSL-1.1
// Change Date: Four years after first public distribution of this version under BUSL-1.1.
// Change License: MPL-2.0 (see LICENSE).

package vector

import (
	"context"
	"fmt"
	"sort"

	"github.com/docker/docker/api/types"
	swarmtypes "github.com/docker/docker/api/types/swarm"
	dockerclient "github.com/docker/docker/client"
	"github.com/microstacks/stack/block"
)

type catalog struct {
	context context.Context
	client  *dockerclient.Client
}

func catalogue(client *dockerclient.Client, contexts ...context.Context) catalog {
	ctx := context.Background()
	if len(contexts) > 0 && contexts[0] != nil {
		ctx = contexts[0]
	}
	return catalog{context: ctx, client: client}
}

func (current catalog) stack(domain string) (string, error) {
	services, err := current.client.ServiceList(current.context, types.ServiceListOptions{})
	if err != nil {
		return "", err
	}
	for _, service := range services {
		if service.Spec.Labels[BlockLabel] != "" || !gateway(service.Spec.Labels[block.TYPE]) {
			continue
		}
		if envValue(service.Spec.TaskTemplate.ContainerSpec, "DOMAIN") != domain {
			continue
		}
		if stack := service.Spec.Labels[block.STACK]; stack != "" {
			return stack, nil
		}
	}
	return "", fmt.Errorf("block stack %s not found; assemble it first", domain)
}

func (current catalog) blocks(stack string) ([]swarmtypes.Service, error) {
	services, err := current.client.ServiceList(current.context, types.ServiceListOptions{})
	if err != nil {
		return nil, err
	}
	var result []swarmtypes.Service
	for _, service := range services {
		if service.Spec.Labels[BlockLabel] != "" || service.Spec.Labels[block.BLOCK] == "" {
			continue
		}
		if service.Spec.Labels[block.STACK] == stack {
			result = append(result, service)
		}
	}
	sortServices(result)
	return result, nil
}

func internalParents(sources []swarmtypes.Service) map[string][]string {
	local := map[string]bool{}
	paths := map[string]string{}
	router := ""
	for _, source := range sources {
		labels := source.Spec.Labels
		hash := labels[block.BLOCK]
		if hash == "" {
			continue
		}
		local[hash] = true
		if linked(labels) {
			continue
		}
		paths[normalizePath(labels[block.PATH])] = hash
		if gateway(labels[block.TYPE]) {
			router = hash
		}
	}

	parents := map[string][]string{}
	for _, source := range sources {
		labels := source.Spec.Labels
		target := block.Target(labels)
		if target == "" || !local[target] {
			continue
		}
		parent := router
		if location := labels[block.PARENT]; location != "" {
			parent = paths[normalizePath(location)]
		}
		if parent == "" || contains(parents[target], parent) {
			continue
		}
		parents[target] = append(parents[target], parent)
	}
	for target := range parents {
		sort.Strings(parents[target])
	}
	return parents
}

func contains(values []string, target string) bool {
	for _, value := range values {
		if value == target {
			return true
		}
	}
	return false
}

func route(services []swarmtypes.Service) string {
	for _, service := range services {
		if gateway(service.Spec.Labels[block.TYPE]) {
			return service.Spec.Labels[block.ROUTING]
		}
	}
	return ""
}
