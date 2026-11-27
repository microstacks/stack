// Copyright 2026 Infranet Technologies, PBC
// Author: Ashish Thakwani
// SPDX-License-Identifier: BUSL-1.1
// Change Date: Four years after first public distribution of this version under BUSL-1.1.
// Change License: MPL-2.0 (see LICENSE).

package vector

type Header struct {
	Key   string `json:"key"`
	Value string `json:"value"`
}

func (header Header) Apply(target Vector) (Vector, error) {
	state := target.snapshot()
	if state.Headers == nil {
		state.Headers = make(map[string]string)
	}
	state.Headers[header.Key] = header.Value
	return target, nil
}

func (header Header) Add() Modify {
	return func(target Vector) (Vector, error) {
		return header.Apply(target)
	}
}

func (header Header) Remove() Modify {
	return func(target Vector) (Vector, error) {
		delete(target.snapshot().Headers, header.Key)
		return target, nil
	}
}
