// Copyright 2026 Infranet Technologies, PBC
// Author: Ashish Thakwani
// SPDX-License-Identifier: BUSL-1.1
// Change Date: Four years after first public distribution of this version under BUSL-1.1.
// Change License: MPL-2.0 (see LICENSE).

package vector

import "time"

type created struct {
	timestamp time.Time
}

func (property created) Apply(target Vector) (Vector, error) {
	target.snapshot().Created = property.timestamp
	return target, nil
}

func Created(timestamp time.Time) Property {
	return created{timestamp: timestamp}
}
