// Copyright 2026 Infranet Technologies, PBC
// Author: Ashish Thakwani
// SPDX-License-Identifier: BUSL-1.1
// Change Date: Four years after first public distribution of this version under BUSL-1.1.
// Change License: MPL-2.0 (see LICENSE).

package component

import (
	"fmt"
	pathpkg "path"
	"strconv"

	"github.com/microstacks/stack/block"
)

const httpPort = "com.microstacks.block.http.port"

type Component struct {
	block.Block
}

// Apply adds transport routing for a component.
func (component Component) Apply(target block.Block) (block.Block, error) {
	var err error

	if component.Block != nil {
		target, err = component.Block.Apply(target)
		if err != nil {
			return nil, err
		}
	}

	current := target.Inspect()
	gateway := current.Gateway.Inspect()

	// Components route by path only — no Host() rule needed.
	// Nested domains are not supported, so the component's own path segment
	// is sufficient to distinguish it from sibling components.
	route := current.Path
	targetPort := current.Labels[httpPort]
	endpoints := current.Endpoints
	if targetPort == "" {
		if len(endpoints) == 0 && current.Link != nil {
			referenced := current.Link.Inspect()
			targetPort = referenced.Labels[httpPort]
			endpoints = referenced.Endpoints
		}
	}
	if targetPort == "" {
		targetPort = "80"
		for _, endpoint := range endpoints {
			if endpoint.Protocol == "tcp" {
				targetPort = fmt.Sprintf("%d", endpoint.Port)
				if endpoint.Port == 80 {
					break
				}
			}
		}
	}
	if current.Link == nil {
		target, err = expose(target, targetPort)
		if err != nil {
			return nil, err
		}
	}
	if gateway.Labels[block.RULE] == "" || gateway.Labels[block.ROUTE] == "" || gateway.Labels[block.PORT] == "" {
		return target, nil
	}

	rule := fmt.Sprintf(gateway.Labels[block.RULE], current.Hash)
	path := fmt.Sprintf(gateway.Labels[block.ROUTE], route)
	middleware := fmt.Sprintf(gateway.Labels[block.MIDDLEWARE], current.Hash)
	port := fmt.Sprintf(gateway.Labels[block.PORT], current.Hash)
	replace := fmt.Sprintf(gateway.Labels[block.REPLACE], current.Hash)
	strip := fmt.Sprintf(gateway.Labels[block.STRIP], current.Hash)

	mode := block.Normalize(current.Mode)
	if mode == "absolute" {
		templates := []block.Template{
			block.Virtualize{Gateway: current.Gateway},
			block.Label{Key: rule, Value: path},
			block.Drop{Key: middleware},
			block.Drop{Key: replace},
			block.Drop{Key: strip},
			block.Label{Key: port, Value: targetPort},
		}
		return block.Spec(templates...).Apply(target)
	}

	prefix := pathpkg.Dir(route)
	if mode == "relative" {
		prefix = route
	}
	if mode == "relative" && current.Prefix != "" {
		prefix = current.Prefix
		if prefix == "auto" {
			prefix = route
		}
	}
	if prefix == "." || prefix == "/" {
		templates := []block.Template{
			block.Virtualize{Gateway: current.Gateway},
			block.Label{Key: rule, Value: path},
			block.Drop{Key: middleware},
			block.Drop{Key: replace},
			block.Drop{Key: strip},
			block.Label{Key: port, Value: targetPort},
		}
		return block.Spec(templates...).Apply(target)
	}

	templates := []block.Template{
		block.Virtualize{Gateway: current.Gateway},
		block.Label{Key: rule, Value: path},
		block.Label{Key: middleware, Value: current.Hash},
		block.Label{Key: strip, Value: prefix},
		block.Drop{Key: replace},
		block.Label{Key: port, Value: targetPort},
	}
	return block.Spec(templates...).Apply(target)
}

func expose(target block.Block, port string) (block.Block, error) {
	if port == "" || port == "80" {
		return target, nil
	}
	value, err := strconv.ParseUint(port, 10, 16)
	if err != nil {
		return nil, err
	}
	return block.Endpoint{Port: uint16(value), Protocol: "tcp", Virtual: 80}.Apply(target)
}

func Block(artifact block.Artifact, opts ...block.Option) block.Block {
	opts = append(opts,
		block.Rank(1),
		block.Kind(block.COMPONENT),
	)
	component := block.New(artifact, opts...)

	return Component{Block: component}
}
