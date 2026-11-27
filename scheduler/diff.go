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
	return values("", normalize(blockSpec), normalize(vectorSpec))
}

func decode(payload []byte) (map[string]any, error) {
	var decoded map[string]any
	if err := json.Unmarshal(payload, &decoded); err != nil {
		return nil, err
	}
	return decoded, nil
}

func normalize(value any) any {
	switch typed := value.(type) {
	case map[string]any:
		result := map[string]any{}
		for key, value := range typed {
			result[key] = normalize(value)
		}
		return result
	case []any:
		if keyed, ok := keyed(typed); ok {
			return keyed
		}
		result := make([]any, 0, len(typed))
		for _, value := range typed {
			result = append(result, normalize(value))
		}
		return result
	default:
		return value
	}
}

func keyed(values []any) (map[string]any, bool) {
	result := map[string]any{}
	for _, value := range values {
		object, ok := value.(map[string]any)
		if !ok {
			return nil, false
		}
		key := key(object)
		if key == "" {
			return nil, false
		}
		result[key] = normalize(object)
	}
	return result, true
}

func key(object map[string]any) string {
	if key, ok := object["key"].(string); ok && key != "" {
		return key
	}
	if target, ok := object["target"].(string); ok && target != "" {
		return target
	}
	return ""
}

func values(path string, desired any, actual any) []Detail {
	if equal(desired, actual) {
		return nil
	}

	desiredMap, desiredOK := desired.(map[string]any)
	actualMap, actualOK := actual.(map[string]any)
	if desiredOK && actualOK {
		keys := map[string]bool{}
		for key := range desiredMap {
			keys[key] = true
		}
		for key := range actualMap {
			keys[key] = true
		}
		var ordered []string
		for key := range keys {
			ordered = append(ordered, key)
		}
		sort.Strings(ordered)
		var result []Detail
		for _, key := range ordered {
			result = append(result, values(join(path, key), desiredMap[key], actualMap[key])...)
		}
		return result
	}

	desiredList, desiredOK := desired.([]any)
	actualList, actualOK := actual.([]any)
	if desiredOK && actualOK {
		limit := len(desiredList)
		if len(actualList) > limit {
			limit = len(actualList)
		}
		var result []Detail
		for index := 0; index < limit; index++ {
			var left any
			var right any
			if index < len(desiredList) {
				left = desiredList[index]
			}
			if index < len(actualList) {
				right = actualList[index]
			}
			result = append(result, values(fmt.Sprintf("%s[%d]", path, index), left, right)...)
		}
		return result
	}

	return []Detail{{Field: path, Block: scalar(desired), Vector: scalar(actual)}}
}

func join(prefix string, field string) string {
	if prefix == "" {
		return field
	}
	return prefix + "." + field
}

func equal(left any, right any) bool {
	leftJSON, leftErr := json.Marshal(left)
	rightJSON, rightErr := json.Marshal(right)
	return leftErr == nil && rightErr == nil && bytes.Equal(leftJSON, rightJSON)
}

func scalar(value any) string {
	if value == nil {
		return ""
	}
	switch typed := value.(type) {
	case string:
		return typed
	case float64:
		if typed == float64(int64(typed)) {
			return fmt.Sprintf("%d", int64(typed))
		}
		return fmt.Sprintf("%v", typed)
	case bool:
		return fmt.Sprintf("%t", typed)
	default:
		payload, err := json.Marshal(typed)
		if err != nil {
			return fmt.Sprint(typed)
		}
		return string(payload)
	}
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
