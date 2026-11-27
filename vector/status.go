// Copyright 2026 Infranet Technologies, PBC
// Author: Ashish Thakwani
// SPDX-License-Identifier: BUSL-1.1
// Change Date: Four years after first public distribution of this version under BUSL-1.1.
// Change License: MPL-2.0 (see LICENSE).

package vector

type status struct {
	value string
}

func (property status) Apply(target Vector) (Vector, error) {
	target.snapshot().Status = property.value
	return target, nil
}

func Status(value string) Property {
	return status{value: value}
}
