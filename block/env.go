// Copyright 2026 Infranet Technologies, PBC
// Author: Ashish Thakwani
// SPDX-License-Identifier: BUSL-1.1
// Change Date: Four years after first public distribution of this version under BUSL-1.1.
// Change License: MPL-2.0 (see LICENSE).

package block

import (
	"fmt"
	"strings"
)

const (
	ENV = "com.microstacks.block.env"
)

// Endpoint represents a network endpoint with a raw IP, Port, and Protocol
type Env struct {
	Key   string
	Value string
}

func (_ Env) Parse(env string) (Env, bool) {
	key, val, ok := strings.Cut(env, "=")
	return Env{Key: key, Value: val}, ok
}

// Assign method for Endpoint
func (env Env) Apply(B Block) (Block, error) {
	found := false
	for i, e := range B.spec().Envs {
		if env.Key == e.Key {
			debug("[%s] Overwriting Env %s (was %s)\n", B.spec().Hash, env.String(), e.String())
			B.spec().Envs[i] = env
			found = true
			break
		}
	}
	if !found {
		debug("[%s] Adding Env %s\n", B.spec().Hash, env.String())
		B.spec().Envs = append(B.spec().Envs, env)
	}
	return B, nil
}

// Add method to return a block.Modify function that adds an endpoint to the Docker
func (env Env) Add() Modify {
	return func(B Block) (Block, error) {
		return env.Apply(B)
	}
}

// Remove method to return a block.Modify function that removes an endpoint from the Docker
func (env Env) Remove() Modify {
	return func(B Block) (Block, error) {
		for i, e := range B.spec().Envs {
			if env.Key == e.Key {
				B.spec().Envs = append(B.spec().Envs[:i], B.spec().Envs[i+1:]...)
				return B, nil
			}
		}
		return B, fmt.Errorf("env %s=%s not found", env.Key, env.Value)
	}
}

// Assign method for Endpoint
func (env Env) String() string {
	return fmt.Sprintf("%s=%s", env.Key, env.Value)
}
