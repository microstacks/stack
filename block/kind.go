// Copyright 2026 Infranet Technologies, PBC
// Author: Ashish Thakwani
// SPDX-License-Identifier: BUSL-1.1
// Change Date: Four years after first public distribution of this version under BUSL-1.1.
// Change License: MPL-2.0 (see LICENSE).

package block

// Kind sets the block type - used as an Option
func Kind(kind string) Option {
	return func(b Block) Block {
		debug("[%s] Setting Type %s\n", b.spec().Hash, kind)
		b.spec().Type = kind
		return b
	}
}
