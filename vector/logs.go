// Copyright 2026 Infranet Technologies, PBC
// Author: Ashish Thakwani
// SPDX-License-Identifier: BUSL-1.1
// Change Date: Four years after first public distribution of this version under BUSL-1.1.
// Change License: MPL-2.0 (see LICENSE).

package vector

type Log struct {
	Timestamp string `json:"timestamp"`
	Stream    string `json:"stream"`
	Message   string `json:"message"`
}

type logs struct {
	entries []Log
}

func (property logs) Apply(target Vector) (Vector, error) {
	target.snapshot().Logs = property.entries
	return target, nil
}

func Logs(entries ...Log) Property {
	return logs{entries: entries}
}
