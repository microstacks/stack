// Copyright 2026 Infranet Technologies, PBC
// Author: Ashish Thakwani
// SPDX-License-Identifier: BUSL-1.1
// Change Date: Four years after first public distribution of this version under BUSL-1.1.
// Change License: MPL-2.0 (see LICENSE).

package block

import (
	"fmt"
)

const (
	PATH      = "com.microstacks.block.path"
	PARENT    = "com.microstacks.block.parent"
	TYPE      = "com.microstacks.block.type"
	GATEWAY   = "gateway"
	ROUTER    = "router"
	COMPONENT = "component"
	SERVICE   = "service"
	LINK      = "com.microstacks.block.link"
	RANK      = "com.microstacks.block.rank"
	BRIDGE    = "com.microstacks.block.bridge"
	STACK     = "com.microstacks.stack"
	RESTART   = "com.microstacks.restart.policy"
)

const (
	RESTART_NONE = "none"
)

// Public Label struct used in the API
type Label struct {
	Key       string
	Value     string
	overwrite bool
}

func (label Label) String() string {
	return fmt.Sprintf("%s=%s", label.Key, label.Value)
}

// Assign method for Label
func (label Label) Apply(B Block) (Block, error) {
	debug("[%s] Adding Label %s\n", B.spec().Hash, label.String())
	if B.spec().Labels == nil {
		B.spec().Labels = map[string]string{}
	}
	if !label.overwrite {
		if _, exists := B.spec().Labels[label.Key]; exists {
			return B, fmt.Errorf("label %s already exists", label.Key)
		}
	}
	B.spec().Labels[label.Key] = label.Value
	return B, nil
}

// Add method for Label
func (label Label) Add() Modify {
	return func(B Block) (Block, error) {
		return label.Apply(B)
	}
}

// Remove method for Label
func (label Label) Remove() Modify {
	return func(B Block) (Block, error) {
		if _, exists := B.spec().Labels[label.Key]; !exists {
			return B, fmt.Errorf("label %s not found", label.Key)
		}
		delete(B.spec().Labels, label.Key)
		return B, nil
	}
}

// Drop is a Template that silently removes a label if it exists.
// Unlike Label.Remove() (which is a Modify), Drop can be used inside Spec().
type Drop struct {
	Key string
}

func (drop Drop) Apply(target Block) (Block, error) {
	delete(target.spec().Labels, drop.Key)
	return target, nil
}

// ContainerLabel is applied to the runtime task/container spec. It is separate
// from Label so image metadata and Microstacks control-plane labels can stay on
// the service while user-selected provider labels can also reach the container.
type ContainerLabel struct {
	Key       string
	Value     string
	overwrite bool
}

func (label ContainerLabel) String() string {
	return fmt.Sprintf("%s=%s", label.Key, label.Value)
}

func (label ContainerLabel) Apply(B Block) (Block, error) {
	debug("[%s] Adding ContainerLabel %s\n", B.spec().Hash, label.String())
	if B.spec().ContainerLabels == nil {
		B.spec().ContainerLabels = map[string]string{}
	}
	if !label.overwrite {
		if _, exists := B.spec().ContainerLabels[label.Key]; exists {
			return B, fmt.Errorf("container label %s already exists", label.Key)
		}
	}
	B.spec().ContainerLabels[label.Key] = label.Value
	return B, nil
}

func (label ContainerLabel) Add() Modify {
	return func(B Block) (Block, error) {
		return label.Apply(B)
	}
}

func (label ContainerLabel) Remove() Modify {
	return func(B Block) (Block, error) {
		if B.spec().ContainerLabels == nil {
			return B, nil
		}
		delete(B.spec().ContainerLabels, label.Key)
		return B, nil
	}
}
