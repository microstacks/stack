// Copyright 2026 Infranet Technologies, PBC
// Author: Ashish Thakwani
// SPDX-License-Identifier: BUSL-1.1
// Change Date: Four years after first public distribution of this version under BUSL-1.1.
// Change License: MPL-2.0 (see LICENSE).

package vector

type subscribe struct {
	logger Logger
}

func (property subscribe) Apply(target Vector) (Vector, error) {
	target.snapshot().logger = property.logger
	return target, nil
}

func Subscribe(logger Logger) Property {
	return subscribe{logger: logger}
}
