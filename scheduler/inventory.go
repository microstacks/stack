// Copyright 2026 Infranet Technologies, PBC
// Author: Ashish Thakwani
// SPDX-License-Identifier: BUSL-1.1
// Change Date: Four years after first public distribution of this version under BUSL-1.1.
// Change License: MPL-2.0 (see LICENSE).

package scheduler

import (
	"context"
	"strings"
	"time"

	"github.com/docker/docker/api/types"
	backend "github.com/docker/docker/client"
	"github.com/microstacks/stack/block"
	"github.com/microstacks/stack/vector"
)

// Record describes a vector or a declared dependency without Docker API types.
type Record struct {
	Kind, Image, Node, IP, Status, Address, Target string
	Created                                        time.Time
}

type listing struct {
	target    string
	recursive bool
}

// Listing selects the vectors to include in an inventory.
type Listing func(*listing)

// Target selects a Vector Map, vector path, or vector.
func Target(address string) Listing {
	return func(selection *listing) { selection.target = address }
}

// Recursive includes child vectors and dependencies.
func Recursive() Listing {
	return func(selection *listing) { selection.recursive = true }
}

// Inventory reads vectors from the configured endpoint. The boolean is true
// when the requested map exists or when no target was specified.
func Inventory(endpoint string, options ...Listing) ([]Record, bool, error) {
	selection := listing{}
	for _, option := range options {
		option(&selection)
	}
	ctx := context.Background()
	client, err := vector.Client(endpoint)
	if err != nil {
		return nil, false, err
	}
	defer client.Close()

	maps, err := vector.List(ctx, client)
	if err != nil {
		return nil, false, err
	}
	nodes := locate(ctx, client)
	matched := selection.target == ""
	var records []Record
	for _, mapping := range maps {
		if selection.target != "" && selection.target != mapping.Name && !strings.HasPrefix(selection.target, mapping.Name+"/") {
			continue
		}
		matched = true
		instances, err := mapping.Entries()
		if err != nil {
			return nil, true, err
		}
		paths := destinations(instances)
		for _, current := range instances {
			labels := current.Service.Spec.Labels
			link := labels[block.LINK] != ""
			address := vector.VectorAddress(current.Map, current.Path, current.Type, current.Index)
			if link {
				address = path(current)
			}
			if !selection.visible(mapping.Name, address) {
				continue
			}
			record := Record{Kind: current.Type, Address: address}
			if spec := current.Service.Spec.TaskTemplate.ContainerSpec; spec != nil {
				record.Image = spec.Image
			}
			if link {
				record.Target = paths[block.Target(labels)]
				record.Status = "unbound"
				if record.Target != "" {
					record.Status = "linked"
				}
				record.Created = current.Service.CreatedAt
			} else {
				snapshot := current.Snapshot()
				if err := snapshot.Failure(); err != nil {
					return nil, true, err
				}
				record.Status, record.Created = snapshot.Status, snapshot.Created
				record.Node = snapshot.Node
				if node, found := nodes[snapshot.Node]; found {
					record.Node, record.IP = node.name, node.ip
				}
			}
			records = append(records, record)
		}
	}
	return records, matched, nil
}

func (selection listing) visible(mapping, address string) bool {
	if selection.target == "" || selection.target == mapping {
		return selection.recursive || address == mapping
	}
	if selection.target == address {
		return true
	}
	return selection.recursive && strings.HasPrefix(address, strings.TrimRight(selection.target, "/")+"/")
}

func destinations(instances []vector.Instance) map[string]string {
	paths := map[string]string{}
	for _, current := range instances {
		if current.Block != "" && current.Service.Spec.Labels[block.LINK] == "" {
			paths[current.Block] = path(current)
		}
	}
	return paths
}

func path(current vector.Instance) string {
	if current.Type == block.GATEWAY || current.Type == block.ROUTER {
		return current.Map
	}
	return current.Map + "/" + strings.TrimPrefix(current.Path, "/")
}

type node struct{ name, ip string }

func locate(ctx context.Context, client *backend.Client) map[string]node {
	nodes, err := client.NodeList(ctx, types.NodeListOptions{})
	if err != nil {
		return nil
	}
	result := make(map[string]node, len(nodes))
	for _, current := range nodes {
		result[current.ID] = node{name: current.Description.Hostname, ip: current.Status.Addr}
	}
	return result
}
