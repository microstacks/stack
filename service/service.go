// Copyright 2026 Infranet Technologies, PBC
// Author: Ashish Thakwani
// SPDX-License-Identifier: BUSL-1.1
// Change Date: Four years after first public distribution of this version under BUSL-1.1.
// Change License: MPL-2.0 (see LICENSE).

package service

import (
	"github.com/microstacks/stack/block"
)

const (
	BIND = "com.microstacks.block.bind"
)

type Service struct {
	block.Block
}

// Apply marks a service for network-address binding.
func (service Service) Apply(target block.Block) (block.Block, error) {
	if service.Block != nil {
		var err error
		target, err = service.Block.Apply(target)
		if err != nil {
			return nil, err
		}
	}

	return block.Spec(
		block.Env{Key: BIND, Value: "true"},
	).Apply(target)
}

func Block(artifact block.Artifact, opts ...block.Option) block.Block {
	opts = append(opts,
		block.Rank(2),
		block.Kind(block.SERVICE),
	)
	service := block.New(artifact, opts...)

	return Service{Block: service}
}
