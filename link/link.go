// Copyright 2026 Infranet Technologies, PBC
// Author: Ashish Thakwani
// SPDX-License-Identifier: BUSL-1.1
// Change Date: Four years after first public distribution of this version under BUSL-1.1.
// Change License: MPL-2.0 (see LICENSE).

package link

import (
	"github.com/microstacks/stack/block"
)

// Link wraps a block and provides linking behavior
type Link struct {
	block.Block
	reference block.Block // The block being linked to
}

// Apply configures the link by recording the source reference before walking
// the embedded chain. Component routing can then use the referenced block's
// HTTP endpoint without copying the referenced block's runtime metadata.
func (link Link) Apply(target block.Block) (block.Block, error) {
	var err error
	target, err = block.Link{Block: link.reference}.Apply(target)
	if err != nil {
		return nil, err
	}

	// Walk embedded chain after the reference is present so type-specific
	// routing labels can inspect the target without applying its behavior.
	if link.Block != nil {
		target, err = link.Block.Apply(target)
		if err != nil {
			return nil, err
		}
	}

	return target, nil
}

// Block creates a new linked block that references the given block
// The caller should wrap the base block in its type-specific wrapper before passing
// Expected call: link.Block(chain.Block(block.New(...)), ref)
// Result: Link{TypeSpecificBlock{*block}}
func Block(wrapped block.Block, ref block.Block) block.Block {
	// Wrap in Link - final structure: Link{TypeSpecificBlock{*block}}
	// After Stack(), Docker wrapper is added: Link{TypeSpecificBlock{Docker{*block}}}
	return Link{
		Block:     wrapped,
		reference: ref,
	}
}
