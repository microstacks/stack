// Copyright 2026 Infranet Technologies, PBC
// Author: Ashish Thakwani
// SPDX-License-Identifier: BUSL-1.1
// Change Date: Four years after first public distribution of this version under BUSL-1.1.
// Change License: MPL-2.0 (see LICENSE).

package backend

import "github.com/microstacks/stack/block"

// Gateway is the minimal router boundary required by block composition.
// Filesystem repositories use hub.Gateway for persistence; this type remains
// useful when constructing an in-memory tree in tests or integrations.
type Gateway struct {
	block.Block
	Name string
}

// Domain identifies the stack represented by the gateway.
func (gateway Gateway) Domain() string {
	return gateway.Name
}
