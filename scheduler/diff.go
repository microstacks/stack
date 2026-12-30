// Copyright 2026 Infranet Technologies, PBC
// Author: Ashish Thakwani
// SPDX-License-Identifier: BUSL-1.1
// Change Date: Four years after first public distribution of this version under BUSL-1.1.
// Change License: MPL-2.0 (see LICENSE).

package scheduler

import (
	"bytes"
	"encoding/json"
	"fmt"
	"sort"

	"github.com/docker/docker/api/types/swarm"
	"github.com/microstacks/stack/block"
	"github.com/microstacks/stack/hub"
	"github.com/microstacks/stack/vector"
)

// Change describes drift between a vector and its Block Stack.
type Change struct {
	Status  string   `json:"status"`
	Address string   `json:"vector"`
	Block   string   `json:"block"`
	Vector  string   `json:"revision"`
	Reason  string   `json:"reason,omitempty"`
	Details []Detail `json:"details,omitempty"`
}

// Detail describes one differing spec field.
type Detail struct {
	Field  string `json:"field"`
	Block  string `json:"block"`
	Vector string `json:"vector"`
}

// Diff compares a Vector Map with its Block Stack.
func (current Scheduler) Diff(mapping vector.Map, sources ...hub.Stack) ([]Change, error) {
	projections, err := current.Project(mapping, sources...)
	if err != nil {
		return nil, err
	}
	return compare(projections), nil
}

func compare(projections []vector.Projection) []Change {
	var changes []Change
	for _, projection := range projections {
		switch {
		case projection.Source == nil:
			changes = append(changes, Change{
				Status:  "orphaned",
				Address: projection.Address,
				Block:   "-",
				Vector:  projection.Vector.Block,
			})
		case projection.Vector == nil:
			changes = append(changes, Change{
				Status:  "missing",
				Address: projection.Address,
				Block:   projection.Source.Spec.Labels[block.BLOCK],
				Vector:  "-",
			})
		default:
			desired := canonical(*projection.Spec)
			actual := canonical(projection.Vector.Service.Spec)
			if bytes.Equal(desired, actual) {
				continue
			}
			reason := "spec"
			if projection.Source.Spec.Labels[block.BLOCK] != projection.Vector.Block {
				reason = "revision"
			}
			changes = append(changes, Change{
				Status:  "changed",
				Address: projection.Address,
				Block:   projection.Source.Spec.Labels[block.BLOCK],
				Vector:  projection.Vector.Block,
				Reason:  reason,
				Details: details(desired, actual),
			})
		}
	}
	sort.Slice(changes, func(left, right int) bool {
		return changes[left].Address < changes[right].Address
	})
	return changes
}

func details(desired []byte, actual []byte) []Detail {
	blockSpec, blockErr := decode(desired)
	vectorSpec, vectorErr := decode(actual)
	if blockErr != nil || vectorErr != nil {
		return []Detail{{Field: "spec", Block: string(desired), Vector: string(actual)}}
	}
	return values("", blockSpec, vectorSpec)
}

type value struct {
	object map[string]value
	array  []value
	raw    json.RawMessage
}

func decode(payload []byte) (value, error) {
	var object map[string]json.RawMessage
	if err := json.Unmarshal(payload, &object); err != nil {
		return value{}, err
	}
	return fields(object), nil
}

func fields(object map[string]json.RawMessage) value {
	result := make(map[string]value, len(object))
	for key, payload := range object {
		result[key] = normalize(payload)
	}
	return value{object: result}
}

// Raw values come from a successful JSON decode; only their shape varies here.
func normalize(payload json.RawMessage) value {
	payload = bytes.TrimSpace(payload)
	if len(payload) == 0 || bytes.Equal(payload, []byte("null")) {
		return value{}
	}
	switch payload[0] {
	case '{':
		var object map[string]json.RawMessage
		_ = json.Unmarshal(payload, &object)
		return fields(object)
	case '[':
		var array []json.RawMessage
		_ = json.Unmarshal(payload, &array)
		if object, ok := keyed(array); ok {
			return value{object: object}
		}
		result := make([]value, 0, len(array))
		for _, entry := range array {
			result = append(result, normalize(entry))
		}
		return value{array: result}
	case '"':
		var decoded string
		_ = json.Unmarshal(payload, &decoded)
		payload, _ = json.Marshal(decoded)
	}
	return value{raw: payload}
}

func keyed(array []json.RawMessage) (map[string]value, bool) {
	result := make(map[string]value, len(array))
	for _, entry := range array {
		var object map[string]json.RawMessage
		if err := json.Unmarshal(entry, &object); err != nil {
			return nil, false
		}
		key := identity(object)
		if key == "" {
			return nil, false
		}
		result[key] = fields(object)
	}
	return result, true
}

func identity(object map[string]json.RawMessage) string {
	for _, field := range []string{"key", "target"} {
		var key string
		if json.Unmarshal(object[field], &key) == nil && key != "" {
			return key
		}
	}
	return ""
}

func (current value) MarshalJSON() ([]byte, error) {
	switch {
	case current.object != nil:
		return json.Marshal(current.object)
	case current.array != nil:
		return json.Marshal(current.array)
	default:
		return current.raw.MarshalJSON()
	}
}

func values(path string, desired value, actual value) []Detail {
	if desired.object != nil && actual.object != nil {
		keys := map[string]bool{}
		for key := range desired.object {
			keys[key] = true
		}
		for key := range actual.object {
			keys[key] = true
		}
		var ordered []string
		for key := range keys {
			ordered = append(ordered, key)
		}
		sort.Strings(ordered)
		var result []Detail
		for _, key := range ordered {
			result = append(result, values(join(path, key), desired.object[key], actual.object[key])...)
		}
		return result
	}

	if desired.array != nil && actual.array != nil {
		var result []Detail
		for index := 0; index < max(len(desired.array), len(actual.array)); index++ {
			var left, right value
			if index < len(desired.array) {
				left = desired.array[index]
			}
			if index < len(actual.array) {
				right = actual.array[index]
			}
			result = append(result, values(fmt.Sprintf("%s[%d]", path, index), left, right)...)
		}
		return result
	}

	if desired.object == nil && actual.object == nil && desired.array == nil && actual.array == nil &&
		bytes.Equal(desired.raw, actual.raw) {
		return nil
	}
	return []Detail{{Field: path, Block: scalar(desired), Vector: scalar(actual)}}
}

func join(prefix string, field string) string {
	if prefix == "" {
		return field
	}
	return prefix + "." + field
}

func scalar(current value) string {
	if current.object != nil || current.array != nil {
		payload, _ := json.Marshal(current)
		return string(payload)
	}
	if len(current.raw) > 0 && current.raw[0] == '"' {
		var decoded string
		_ = json.Unmarshal(current.raw, &decoded)
		return decoded
	}
	return string(current.raw)
}

func canonical(spec swarm.ServiceSpec) []byte {
	if spec.EndpointSpec != nil {
		endpoint := *spec.EndpointSpec
		if endpoint.Mode == swarm.ResolutionModeVIP {
			endpoint.Mode = ""
		}
		spec.EndpointSpec = &endpoint
	}
	task := spec.TaskTemplate
	if task.ContainerSpec != nil {
		container := *task.ContainerSpec
		if container.Isolation == "default" {
			container.Isolation = ""
		}
		if len(container.Configs) > 0 {
			// Names identify immutable content; Swarm IDs are assigned at deploy time.
			container.Configs = make([]*swarm.ConfigReference, 0, len(container.Configs))
			for _, reference := range task.ContainerSpec.Configs {
				if reference == nil {
					container.Configs = append(container.Configs, nil)
					continue
				}
				config := *reference
				config.ConfigID = ""
				container.Configs = append(container.Configs, &config)
			}
		}
		task.ContainerSpec = &container
	}
	if task.RestartPolicy != nil {
		restart := *task.RestartPolicy
		if restart.MaxAttempts != nil && *restart.MaxAttempts == 0 {
			restart.MaxAttempts = nil
		}
		task.RestartPolicy = &restart
	}
	if task.Runtime == "container" {
		task.Runtime = ""
	}
	spec.TaskTemplate = task
	payload, err := json.Marshal(spec)
	if err != nil {
		return nil
	}
	return payload
}
