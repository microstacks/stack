// Copyright 2026 Infranet Technologies, PBC
// Author: Ashish Thakwani
// SPDX-License-Identifier: BUSL-1.1
// Change Date: Four years after first public distribution of this version under BUSL-1.1.
// Change License: MPL-2.0 (see LICENSE).

package scheduler

import (
	"context"
	"fmt"
	"strings"

	backend "github.com/docker/docker/client"
	"github.com/microstacks/stack/block"
	"github.com/microstacks/stack/vector"
)

// Selection identifies a Vector Map, a path, or an individual vector.
type Selection struct {
	Endpoint  string
	Address   string
	Recursive bool
}

// Removal lists the map or vectors removed by Kill.
type Removal struct {
	Map     string
	Vectors []string
}

// Kill removes the selected vectors or the full Vector Map.
func Kill(target Selection) (Removal, error) {
	ctx := context.Background()
	client, err := vector.Client(target.Endpoint)
	if err != nil {
		return Removal{}, err
	}
	defer client.Close()
	name, _, _ := strings.Cut(target.Address, "/")
	maps, err := vector.List(ctx, client)
	if err != nil {
		return Removal{}, err
	}
	mapping, err := maps.Find(name)
	if err != nil {
		return Removal{}, err
	}
	if target.Address == mapping.Name && target.Recursive {
		if _, err := vector.RemoveMap(ctx, client, mapping.Name); err != nil {
			return Removal{}, err
		}
		return Removal{Map: mapping.Name}, nil
	}
	_, path, slot, err := vector.ParseTarget(ctx, client, target.Address)
	if err != nil {
		return Removal{}, err
	}
	instances, err := mapping.List()
	if err != nil {
		return Removal{}, err
	}
	selected, err := (remover{address: target.Address, mapping: mapping, path: path, index: slot, recurse: target.Recursive}).vectors(instances)
	if err != nil {
		return Removal{}, err
	}
	var result Removal
	for _, current := range selected {
		address := vector.VectorAddress(current.Map, current.Path, current.Type, current.Index)
		if err := client.ServiceRemove(ctx, current.Service.ID); err != nil && !backend.IsErrNotFound(err) {
			return result, fmt.Errorf("remove vector %s: %w", address, err)
		}
		result.Vectors = append(result.Vectors, address)
	}
	return result, nil
}

type remover struct {
	address string
	mapping vector.Map
	path    string
	index   int
	recurse bool
}

func (current remover) vectors(vectors []vector.Instance) ([]vector.Instance, error) {
	if current.address == current.mapping.Name {
		if current.recurse {
			return vectors, nil
		}
		for _, item := range vectors {
			if item.Type == block.GATEWAY || item.Type == block.ROUTER {
				return []vector.Instance{item}, nil
			}
		}
		return nil, fmt.Errorf("router vector %s not found", current.address)
	}
	if current.index > 0 {
		item, err := vector.FindVector(vectors, current.path, current.index)
		if err != nil {
			return nil, err
		}
		return []vector.Instance{item}, nil
	}
	if !current.recurse {
		return nil, fmt.Errorf("kill expects one vector; use --recursive for vector path %s", current.address)
	}
	var selected []vector.Instance
	for _, item := range vectors {
		if item.Type == block.GATEWAY || item.Type == block.ROUTER {
			continue
		}
		if item.Path == current.path || within(item.Path, current.path) {
			selected = append(selected, item)
		}
	}
	if len(selected) == 0 {
		return nil, fmt.Errorf("no vectors match %s", current.address)
	}
	return selected, nil
}

func within(source, target string) bool {
	return target == "/" || strings.HasPrefix(source, strings.TrimRight(target, "/")+"/")
}
