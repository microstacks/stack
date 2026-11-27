// Copyright 2026 Infranet Technologies, PBC
// Author: Ashish Thakwani
// SPDX-License-Identifier: BUSL-1.1
// Change Date: Four years after first public distribution of this version under BUSL-1.1.
// Change License: MPL-2.0 (see LICENSE).

package block

import "fmt"

const (
	REFERENCE = "com.microstacks.block.reference"
)

type Link struct {
	Block Block
}

func (link Link) String() string {
	return Reference{Block: link.Block}.String()
}

func Target(labels map[string]string) string {
	if path := labels[LINK]; path != "" && path != "true" {
		return path
	}
	return ""
}

// Assign method for Name
func (link Link) Apply(B Block) (Block, error) {
	debug("[%s] Linking %s to %s\n", B.spec().Hash, link.String(), B.spec().Path)
	var err error
	B, err = Reference{Block: link.Block}.Apply(B)
	if err != nil {
		return nil, err
	}
	if B.spec().Type != GATEWAY {
		B.spec().Replicas = 0 // Structural links should always have 0 replicas.
	}

	return B, nil
}

type Reference struct {
	Block Block
}

func (reference Reference) String() string {
	if reference.Block == nil {
		return ""
	}
	return fmt.Sprintf("%s", reference.Block.spec().Hash)
}

func (reference Reference) Apply(B Block) (Block, error) {
	if reference.Block == nil {
		return nil, fmt.Errorf("reference block is nil")
	}
	if reference.Block.spec().Hash == "" {
		return nil, fmt.Errorf("reference block hash is empty")
	}
	B.spec().Link = reference.Block
	B.spec().Labels[LINK] = reference.String()
	referenced := reference.Block.spec()
	if len(B.spec().Endpoints) == 0 {
		B.spec().Endpoints = append([]Endpoint(nil), referenced.Endpoints...)
	}
	if referenced.Network != "" {
		B.spec().Bridge = referenced.Network
	}
	if B.spec().Type == GATEWAY {
		enable := B.spec().Labels[VIRTUALIZE]
		if enable != "" {
			B.spec().Labels[enable] = B.spec().Labels[ENABLE]
		}
		if rule := B.spec().Labels[RULE]; rule != "" {
			if route := B.spec().Labels[ROUTE]; route != "" {
				B.spec().Labels[fmt.Sprintf(rule, B.spec().Hash)] = fmt.Sprintf(route, ROOT)
			}
		}
		if router := B.spec().Labels[REFERENCE]; router != "" {
			B.spec().Labels[fmt.Sprintf(router, B.spec().Hash)] = resource(referenced)
		}
		if priority := B.spec().Labels[PRIORITY]; priority != "" {
			B.spec().Labels[fmt.Sprintf(priority, B.spec().Hash)] = "100"
		}
	}
	return B, nil
}

func (reference Reference) Add() Modify {
	return func(B Block) (Block, error) {
		return reference.Apply(B)
	}
}

func resource(spec *specs) string {
	if spec.Path == "" || spec.Network == "" || spec.Image.String() == "" {
		return spec.Hash
	}
	return MD5(spec.Path + spec.Network + spec.Image.String())
}
