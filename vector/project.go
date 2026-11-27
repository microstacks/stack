// Copyright 2026 Infranet Technologies, PBC
// Author: Ashish Thakwani
// SPDX-License-Identifier: BUSL-1.1
// Change Date: Four years after first public distribution of this version under BUSL-1.1.
// Change License: MPL-2.0 (see LICENSE).

package vector

import (
	"context"

	swarmtypes "github.com/docker/docker/api/types/swarm"
	dockerclient "github.com/docker/docker/client"
	"github.com/microstacks/stack/block"
)

type Projection struct {
	Address string
	Source  *swarmtypes.Service
	Vector  *Instance
	Spec    *swarmtypes.ServiceSpec
}

type Model struct {
	Context context.Context
	Client  *dockerclient.Client
	Map     Map
	Sources []swarmtypes.Service
}

func (model Model) Project() ([]Projection, error) {
	catalog := catalogue(model.Client, model.Context)
	sources := model.Sources
	if len(sources) == 0 {
		stack, err := catalog.stack(model.Map.Control)
		if err != nil {
			return nil, err
		}
		sources, err = catalog.blocks(stack)
		if err != nil {
			return nil, err
		}
	}
	model.Map.context = model.Context
	model.Map.client = model.Client
	vectors, err := model.Map.List()
	if err != nil {
		return nil, err
	}
	mapping := model.Map
	mapping.resolver = mapGatewayDNS(vectors, model.Map.Network)
	mapping.parents = internalParents(sources)
	mapping.route = route(sources)

	found := map[string]bool{}
	var result []Projection
	for index := range vectors {
		vector := &vectors[index]
		source := match(*vector, sources)
		if source == nil {
			result = append(result, Projection{Address: VectorAddress(vector.Map, vector.Path, vector.Type, vector.Index), Vector: vector})
			continue
		}
		found[source.ID] = true
		current := mapping
		if gateway(vector.Type) || linked(source.Spec.Labels) {
			current.resolver = ""
		}
		desired := current.Spec(*source, Slot(vector.Index))
		desired.Annotations.Name = vector.Service.Spec.Name
		desired.Mode = vector.Service.Spec.Mode
		desired.TaskTemplate.Placement = vector.Service.Spec.TaskTemplate.Placement
		desired.TaskTemplate.ForceUpdate = vector.Service.Spec.TaskTemplate.ForceUpdate
		result = append(result, Projection{
			Address: VectorAddress(vector.Map, vector.Path, vector.Type, vector.Index),
			Source:  source,
			Vector:  vector,
			Spec:    &desired,
		})
	}
	for index := range sources {
		source := &sources[index]
		if !missingVector(*source, found) {
			continue
		}
		result = append(result, Projection{Address: address(model.Map, *source), Source: source})
	}
	return result, nil
}

func missingVector(source swarmtypes.Service, found map[string]bool) bool {
	return !found[source.ID] && !linked(source.Spec.Labels)
}

func match(vector Instance, sources []swarmtypes.Service) *swarmtypes.Service {
	for index := range sources {
		if sources[index].Spec.Labels[block.BLOCK] == vector.Block {
			return &sources[index]
		}
	}
	for index := range sources {
		labels := sources[index].Spec.Labels
		if normalizePath(labels[block.PATH]) == vector.Path && labels[block.TYPE] == vector.Type {
			return &sources[index]
		}
	}
	return nil
}

func address(mapping Map, source swarmtypes.Service) string {
	labels := source.Spec.Labels
	index := 1
	if linked(labels) {
		index = 0
	} else if gateway(labels[block.TYPE]) {
		index = mapping.Index
	}
	return VectorAddress(mapping.Name, normalizePath(labels[block.PATH]), labels[block.TYPE], index)
}
