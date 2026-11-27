// Copyright 2026 Infranet Technologies, PBC
// Author: Ashish Thakwani
// SPDX-License-Identifier: BUSL-1.1
// Change Date: Four years after first public distribution of this version under BUSL-1.1.
// Change License: MPL-2.0 (see LICENSE).

package vector

type fault struct {
	message string
}

func (property fault) Apply(target Vector) (Vector, error) {
	target.snapshot().Error = property.message
	return target, nil
}

func Fault(message string) Property {
	return fault{message: message}
}
