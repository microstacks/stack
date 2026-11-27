// Copyright 2026 Infranet Technologies, PBC
// Author: Ashish Thakwani
// SPDX-License-Identifier: BUSL-1.1
// Change Date: Four years after first public distribution of this version under BUSL-1.1.
// Change License: MPL-2.0 (see LICENSE).

package vector

import "fmt"

const (
	PROPERTY = "com.microstacks.property"
	HEADER   = "header"
)

type Property interface {
	Apply(Vector) (Vector, error)
}

type Modify func(Vector) (Vector, error)

// Vector is one runtime execution of a block.
type Vector interface {
	Snapshot() instance
	Snap(properties ...Property) (Vector, error)
	Logs() ([]Log, error)
	snapshot() *instance
}

type vector struct {
	*instance
}

func New() Vector {
	return vector{instance: &instance{}}
}

func (vector vector) Snapshot() instance {
	return *vector.instance
}

func (parent vector) Snap(properties ...Property) (Vector, error) {
	child := vector{instance: &instance{Weight: parent.Weight}}
	var result Vector = child
	for key, value := range parent.Headers {
		result, _ = Header{Key: key, Value: value}.Apply(result)
	}
	for _, property := range properties {
		var err error
		result, err = property.Apply(result)
		if err != nil {
			return nil, fmt.Errorf("apply vector property: %w", err)
		}
	}
	return result, nil
}

func (current vector) Logs() ([]Log, error) {
	if current.logger == nil {
		return current.instance.Logs, nil
	}
	return current.logger()
}

func (vector vector) snapshot() *instance {
	return vector.instance
}
