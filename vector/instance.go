// Copyright 2026 Infranet Technologies, PBC
// Author: Ashish Thakwani
// SPDX-License-Identifier: BUSL-1.1
// Change Date: Four years after first public distribution of this version under BUSL-1.1.
// Change License: MPL-2.0 (see LICENSE).

package vector

import "time"

type Logger func() ([]Log, error)

type instance struct {
	Weight  int               `json:"Weight"`
	Headers map[string]string `json:"Headers"`
	ID      string            `json:"ID"`
	Node    string            `json:"Node"`
	Status  string            `json:"Status"`
	Created time.Time         `json:"Created"`
	Error   string            `json:"Error"`
	Logs    []Log             `json:"Logs"`
	logger  Logger            `json:"-"`
	failure error
}

// Failure reports an error fetching task state, not a fault reported by the task.
func (current instance) Failure() error {
	return current.failure
}
