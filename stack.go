// Copyright 2026 Infranet Technologies, PBC
// Author: Ashish Thakwani
// SPDX-License-Identifier: BUSL-1.1
// Change Date: Four years after first public distribution of this version under BUSL-1.1.
// Change License: MPL-2.0 (see LICENSE).

package stack

import (
	"github.com/microstacks/stack/hub"
)

type setting struct {
	host string
}

type Option func(*setting)

// Host selects the host containing the Block Stack.
func Host(address string) Option {
	return func(current *setting) {
		current.host = address
	}
}

// Hub returns the Block Stack identified by name from a repository.
func Hub(name string, options ...Option) (hub.Gateway, error) {
	config := setting{host: "."}
	for _, option := range options {
		option(&config)
	}

	repository, err := Connect(config.host)
	if err != nil {
		return hub.Gateway{}, err
	}
	return repository.Gateway(name)
}

// Connect opens a filesystem Block Stack repository.
func Connect(location string) (*hub.Repository, error) {
	return hub.Connect(location)
}
