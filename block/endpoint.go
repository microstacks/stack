// Copyright 2026 Infranet Technologies, PBC
// Author: Ashish Thakwani
// SPDX-License-Identifier: BUSL-1.1
// Change Date: Four years after first public distribution of this version under BUSL-1.1.
// Change License: MPL-2.0 (see LICENSE).

package block

import (
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

const (
	NETWORK  = "com.microstacks.block.network"
	ENDPOINT = "com.microstacks.block.endpoint"
)

// Compiled once to avoid re-compiling on every Parse call.
var pattern = regexp.MustCompile(`com\.microstacks\.block\.endpoint\.(tcp|udp)\.(\d+)=(.*)`)

// Endpoint represents a network endpoint with a raw IP, Port, and Protocol
type Endpoint struct {
	Port     uint16          `json:"port"`
	Protocol string          `json:"protocol"`
	Virtual  uint16          `json:"virtual,omitempty"`
	Block    string          `json:"-"`
	exports  map[string]bool `json:"-"`
}

func (endpoint Endpoint) String() string {
	exports := make([]string, 0, len(endpoint.exports))
	for block := range endpoint.exports {
		if strings.TrimSpace(block) == "" {
			continue
		}
		exports = append(exports, block)
	}
	sort.Strings(exports)
	for index, block := range exports {
		if endpoint.Virtual != 0 && endpoint.Virtual != endpoint.Port {
			exports[index] = fmt.Sprintf("%s:%d", block, endpoint.Virtual)
		}
	}
	return fmt.Sprintf(ENDPOINT+".%s.%d=%s", endpoint.Protocol, endpoint.Port, strings.Join(exports, ","))
}

func (endpoint Endpoint) Exports() []string {
	exports := make([]string, 0, len(endpoint.exports))
	for block := range endpoint.exports {
		block = strings.TrimSpace(block)
		if block != "" {
			exports = append(exports, block)
		}
	}
	sort.Strings(exports)
	return exports
}

func (_ Endpoint) Parse(env string) (Endpoint, error) {
	endpoint := Endpoint{exports: map[string]bool{}}

	matches := pattern.FindStringSubmatch(env)
	if len(matches) != 4 {
		return endpoint, fmt.Errorf("endpoint env not in expected format")
	}

	endpoint.Protocol = matches[1]
	port, err := strconv.ParseUint(matches[2], 10, 16)
	if err != nil {
		return endpoint, err // Return error if the conversion fails
	}
	endpoint.Port = uint16(port)
	for _, export := range strings.Split(matches[3], ",") {
		block, virtual := split(strings.TrimSpace(export))
		if block != "" {
			endpoint.exports[block] = true
		}
		if virtual != 0 {
			endpoint.Virtual = virtual
		}
	}

	return endpoint, nil
}

func split(export string) (string, uint16) {
	if export == "" {
		return "", 0
	}
	block, port, found := strings.Cut(export, ":")
	if !found {
		return export, 0
	}
	value, err := strconv.ParseUint(port, 10, 16)
	if err != nil {
		return export, 0
	}
	return strings.TrimSpace(block), uint16(value)
}

// Assign method for Endpoint
func (endpoint Endpoint) Apply(B Block) (Block, error) {
	if endpoint.exports == nil {
		endpoint.exports = map[string]bool{}
	}

	if strings.TrimSpace(endpoint.Block) != "" {
		endpoint.exports[strings.TrimSpace(endpoint.Block)] = true
	}

	if B.spec().Parent != nil {
		endpoint.exports[B.spec().Parent.spec().Hash] = true
	}

	for i, candidate := range B.spec().Endpoints {
		if candidate.Port == endpoint.Port && candidate.Protocol == endpoint.Protocol {
			for block := range candidate.exports {
				if strings.TrimSpace(block) != "" {
					endpoint.exports[block] = true
				}
			}
			B.spec().Endpoints[i] = endpoint
			return B, nil
		}
	}

	B.spec().Endpoints = append(B.spec().Endpoints, endpoint)
	return B, nil
}

// Add method to return a block.Modify function that adds an endpoint to the Docker
func (endpoint Endpoint) Add(parent Block) Modify {
	return func(B Block) (Block, error) {
		if endpoint.exports == nil {
			endpoint.exports = map[string]bool{}
		}

		if parent != nil {
			endpoint.exports[parent.spec().Hash] = true
		}

		return endpoint.Apply(B)
	}
}

// Remove method to return a block.Modify function that removes an endpoint from the Docker
func (endpoint Endpoint) Remove(parent Block) Modify {
	return func(B Block) (Block, error) {
		for i, e := range B.spec().Endpoints {
			if endpoint.Port == e.Port && endpoint.Protocol == e.Protocol {
				if parent == nil {
					// If no block specified, remove endpoint entirely
					B.spec().Endpoints = append(B.spec().Endpoints[:i], B.spec().Endpoints[i+1:]...)
				} else {
					// Otherwise just remove the export for the specified block
					delete(e.exports, parent.spec().Hash)

					// If no more exports remain, remove the endpoint
					if len(e.exports) == 0 {
						B.spec().Endpoints = append(B.spec().Endpoints[:i], B.spec().Endpoints[i+1:]...)
					} else {
						B.spec().Endpoints[i] = e
					}
				}
				return B, nil
			}
		}
		return B, fmt.Errorf("endpoint %d:%s not found", endpoint.Port, endpoint.Protocol)
	}
}
