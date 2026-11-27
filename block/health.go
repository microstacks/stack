// Copyright 2026 Infranet Technologies, PBC
// Author: Ashish Thakwani
// SPDX-License-Identifier: BUSL-1.1
// Change Date: Four years after first public distribution of this version under BUSL-1.1.
// Change License: MPL-2.0 (see LICENSE).

package block

type Health struct {
	Disabled bool `json:"Disabled,omitempty"`
}

func (health Health) Apply(B Block) (Block, error) {
	B.spec().Health = health
	return B, nil
}
