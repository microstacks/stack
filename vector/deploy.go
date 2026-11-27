// Copyright 2026 Infranet Technologies, PBC
// Author: Ashish Thakwani
// SPDX-License-Identifier: BUSL-1.1
// Change Date: Four years after first public distribution of this version under BUSL-1.1.
// Change License: MPL-2.0 (see LICENSE).

package vector

import (
	"context"
	"fmt"
	"net"
	"time"

	"github.com/docker/docker/api/types"
	swarmtypes "github.com/docker/docker/api/types/swarm"
	dockerclient "github.com/docker/docker/client"
)

// Deployment describes one Vector Map staged from one filesystem Block Stack.
type Deployment struct {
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
func Stage(ctx context.Context, client *dockerclient.Client, source Stack, current Deployment) (Map, error) {
	if len(source.Blocks) == 0 {
		return Map{}, fmt.Errorf("block stack %s has no blocks", current.Control)
	}
	mapping, err := CreateMap(
		ctx,
		client,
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
	for _, block := range source.Blocks {
		if !linked(block.Spec.Labels) {
			continue
		}
		if _, err := mapping.Stage(block); err != nil {
			return Map{}, err
		}
	}
	mapping.parents = internalParents(source.Blocks)
	gatewayDNS := ""
	count := 0
	for _, block := range source.Blocks {
		if linked(block.Spec.Labels) {
			continue
		}
		mapping.resolver = gatewayDNS
		instance, err := mapping.Stage(block, Slot(1))
		if err != nil {
			return Map{}, err
		}
		count++
		if gateway(instance.Type) {
			gatewayDNS, err = waitForGatewayDNS(ctx, client, instance.Service.ID, mapping.Network)
			if err != nil {
				return Map{}, err
			}
		}
	}
	if gatewayDNS == "" {
		return Map{}, fmt.Errorf("block stack %s has no router", current.Control)
	}
	fmt.Printf("Vector map staged: %s (%d vectors, instance %d)\n", mapping.Name, count, mapping.Index)
	fmt.Printf("Domain mapped: %s -> %s\n", mapping.Name, advertise(mapping.Address))
	if current.DNS != "" {
		fmt.Printf("DNS mapped: %s -> %s\n", current.DNS, advertise(current.Address))
	}
	return mapping, nil
}

// Deploy places and starts every staged vector on one Docker Swarm node.
func Deploy(ctx context.Context, client *dockerclient.Client, mapping Map, nodes ...string) error {
	node := ""
	if len(nodes) > 0 {
		node = nodes[0]
	}
	return (Placement{
		Context:   ctx,
		Manager:   client,
		Address:   mapping.Name,
		Node:      node,
		Recursive: true,
	}).Snap()
}

func advertise(address string) string {
	if ip := net.ParseIP(address); ip != nil && ip.IsUnspecified() {
		return "edge assigned address"
	}
	return address
}

func waitForGatewayDNS(ctx context.Context, client *dockerclient.Client, service, network string) (string, error) {
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		current, _, err := client.ServiceInspectWithRaw(ctx, service, types.ServiceInspectOptions{})
		if err != nil {
			return "", err
		}
		if address := GatewayDNS(current, network); address != "" {
			return address, nil
		}
		time.Sleep(100 * time.Millisecond)
	}
	return "", fmt.Errorf("router vector did not receive a network VIP")
}
