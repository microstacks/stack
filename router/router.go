// Copyright 2026 Infranet Technologies, PBC
// Author: Ashish Thakwani
// SPDX-License-Identifier: BUSL-1.1
// Change Date: Four years after first public distribution of this version under BUSL-1.1.
// Change License: MPL-2.0 (see LICENSE).

package router

import (
	"fmt"

	"github.com/microstacks/stack/block"
)

const httpPort = "com.microstacks.block.http.port"

type Router struct {
	block.Block
}

func (router Router) Apply(target block.Block) (block.Block, error) {
	// Walk the embedded chain first (Router -> Docker -> base)
	if router.Block != nil {
		var err error
		target, err = router.Block.Apply(target)
		if err != nil {
			return nil, err
		}
	}

	current := target.Inspect()
	gateway := current.Gateway.Inspect()

	targetPort := current.Labels[httpPort]
	if targetPort == "" {
		targetPort = "80"
		for _, endpoint := range current.Endpoints {
			if endpoint.Protocol == "tcp" {
				targetPort = fmt.Sprintf("%d", endpoint.Port)
				if endpoint.Port == 80 {
					break
				}
			}
		}
	}
	if gateway.Labels[block.RULE] == "" || gateway.Labels[block.HOST] == "" || gateway.Labels[block.PORT] == "" {
		return target, nil
	}

	rule := gateway.Labels[block.RULE]
	port := gateway.Labels[block.PORT]
	host := gateway.Labels[block.HOST]
	rank := gateway.Labels[block.PRIORITY]

	domain := "@"

	key := fmt.Sprintf(rule, current.Hash)
	value := fmt.Sprintf(host, domain)
	service := fmt.Sprintf(port, current.Hash)
	priority := fmt.Sprintf(rank, current.Hash)

	return block.Spec(
		block.Virtualize{Gateway: current.Gateway},
		block.Label{Key: key, Value: value},
		block.Label{Key: service, Value: targetPort},
		block.Label{Key: priority, Value: "10"},
	).Apply(target)
}

func Block(artifact block.Artifact, options ...block.Option) block.Block {
	options = append(options,
		block.Rank(1),
		block.Kind(block.ROUTER),
	)
	// Router wrapper carries Apply() logic; the wrapper itself is not persisted.
	return Router{Block: block.New(artifact, options...)}
}
