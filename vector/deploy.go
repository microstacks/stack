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

// Deployment describes one Vector Map staged from one filesystem Block Stack.
type Deployment struct {
	Context context.Context
	Client  *dockerclient.Client
	Control string
	Name    string
	Address string
	DNS     string
	Runtime string
	Host    string
}

// Stack is a filesystem Block Stack projected into runtime service templates.
type Stack struct {
	Location string
	Blocks   []swarmtypes.Service
}

// Catalog provides projected Block Stacks to operations such as upgrade.
type Catalog map[string]Stack

// Stage creates a Vector Map from a projected Block Stack without starting it.
func (current Deployment) Stage(source Stack) (Map, error) {
	if len(source.Blocks) == 0 {
		return Map{}, fmt.Errorf("block stack %s has no blocks", current.Control)
	}
	mapping, err := CreateMap(
		current.Context,
		current.Client,
		current.Control,
		current.Name,
		current.Address,
		current.DNS,
		Directory(source.Location),
		Runtime(current.Runtime, current.Host),
	)
	if err != nil {
		return Map{}, err
	}
	mapping.route = route(source.Blocks)
	for _, candidate := range source.Blocks {
		if gateway(candidate.Spec.Labels[block.TYPE]) && !linked(candidate.Spec.Labels) {
			mapping.resolver = routerDNS(mapping.name(candidate, mapping.slot(candidate, Slot(1)).index))
			break
		}
	}
	if mapping.resolver == "" {
		return Map{}, fmt.Errorf("block stack %s has no router", current.Control)
	}
	for _, block := range source.Blocks {
		if !linked(block.Spec.Labels) {
			continue
		}
		if _, err := mapping.Stage(block); err != nil {
			return Map{}, err
		}
	}
	mapping.parents = internalParents(source.Blocks)
	count := 0
	for _, block := range source.Blocks {
		if linked(block.Spec.Labels) {
			continue
		}
		if _, err := mapping.Stage(block, Slot(1)); err != nil {
			return Map{}, err
		}
		count++
	}
	fmt.Printf("Vector map staged: %s (%d vectors, instance %d)\n", mapping.Name, count, mapping.Index)
	fmt.Printf("Domain mapped: %s -> %s\n", mapping.Name, advertise(mapping.Address, mapping.DNS))
	if current.DNS != "" {
		fmt.Printf("DNS mapped: %s -> %s\n", current.DNS, advertise(current.Address, current.DNS))
	}
	return mapping, nil
}

// Deploy places and starts every staged vector on one Docker Swarm node.
func (mapping Map) Deploy(nodes ...string) error {
	node := ""
	if len(nodes) > 0 {
		node = nodes[0]
	}
	return (Placement{
		Context:   mapping.context,
		Manager:   mapping.client,
		Address:   mapping.Name,
		Node:      node,
		Recursive: true,
	}).Snap()
}

func advertise(address, domain string) string {
	if address == "" || (address == "0.0.0.0" && domain != "") {
		return "edge assigned address"
	}
	return address
}
