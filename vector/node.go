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
	"strings"
	"time"

	"github.com/docker/docker/api/types"
	swarmtypes "github.com/docker/docker/api/types/swarm"
	dockerclient "github.com/docker/docker/client"
)

// NodeEndpointLabel records the Docker API endpoint used to prepare a Swarm
// node before a vector is placed on it.
const NodeEndpointLabel = "com.microstacks.runtime.docker.endpoint"

type nodes struct {
	context context.Context
	manager *dockerclient.Client
}

func (cluster nodes) find(selector string) (swarmtypes.Node, error) {
	selector = strings.TrimSpace(selector)
	if selector == "" {
		return local(cluster.context, cluster.manager)
	}
	available, err := cluster.manager.NodeList(cluster.context, types.NodeListOptions{})
	if err != nil {
		return swarmtypes.Node{}, fmt.Errorf("list Swarm nodes: %w", err)
	}
	var matches []swarmtypes.Node
	for _, node := range available {
		if owns(node, selector) {
			matches = append(matches, node)
		}
	}
	if len(matches) == 0 {
		return swarmtypes.Node{}, fmt.Errorf("Swarm node %s not found", selector)
	}
	if len(matches) > 1 {
		return swarmtypes.Node{}, fmt.Errorf("Swarm node %s is ambiguous", selector)
	}
	if matches[0].Status.State != swarmtypes.NodeStateReady {
		return swarmtypes.Node{}, fmt.Errorf("Swarm node %s is %s", selector, matches[0].Status.State)
	}
	return matches[0], nil
}

func owns(node swarmtypes.Node, selector string) bool {
	selector = strings.Trim(strings.TrimSpace(selector), "[]")
	return node.ID == selector ||
		strings.EqualFold(node.Description.Hostname, selector) ||
		node.Status.Addr == selector
}

func (cluster nodes) connect(node swarmtypes.Node, selector string) (*dockerclient.Client, bool, error) {
	info, err := cluster.manager.Info(cluster.context)
	if err != nil {
		return nil, false, fmt.Errorf("inspect Docker manager: %w", err)
	}
	if node.ID == info.Swarm.NodeID {
		return cluster.manager, false, nil
	}
	var failures []string
	for _, endpoint := range endpoints(node, selector) {
		client, err := Client(endpoint)
		if err != nil {
			failures = append(failures, endpoint+": "+err.Error())
			continue
		}
		ctx, cancel := context.WithTimeout(cluster.context, 3*time.Second)
		_, err = client.Ping(ctx)
		cancel()
		if err == nil {
			return client, true, nil
		}
		client.Close()
		failures = append(failures, endpoint+": "+err.Error())
	}
	hint := fmt.Sprintf("docker node update --label-add %s=tcp://HOST:PORT %s", NodeEndpointLabel, node.ID)
	return nil, false, fmt.Errorf("Docker API for Swarm node %s is unreachable; set its endpoint with %q (%s)", node.Description.Hostname, hint, strings.Join(failures, "; "))
}

func endpoints(node swarmtypes.Node, selector string) []string {
	var result []string
	appendEndpoint := func(value string) {
		value = strings.TrimSpace(value)
		if value == "" {
			return
		}
		if !strings.Contains(value, "://") {
			host := strings.Trim(value, "[]")
			value = "tcp://" + net.JoinHostPort(host, "2375")
		}
		for _, current := range result {
			if current == value {
				return
			}
		}
		result = append(result, value)
	}
	appendEndpoint(node.Spec.Annotations.Labels[NodeEndpointLabel])
	appendEndpoint(selector)
	appendEndpoint(node.Status.Addr)
	return result
}
