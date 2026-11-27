// Copyright 2026 Infranet Technologies, PBC
// Author: Ashish Thakwani
// SPDX-License-Identifier: BUSL-1.1
// Change Date: Four years after first public distribution of this version under BUSL-1.1.
// Change License: MPL-2.0 (see LICENSE).

package vector

type weight struct {
	percent int
}

func (property weight) Apply(target Vector) (Vector, error) {
	target.snapshot().Weight = property.percent
	return target, nil
}

func Weight(percent int) Property {
	return weight{percent: percent}
}
