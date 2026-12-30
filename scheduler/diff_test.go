// Copyright 2026 Infranet Technologies, PBC
// Author: Ashish Thakwani
// SPDX-License-Identifier: BUSL-1.1
// Change Date: Four years after first public distribution of this version under BUSL-1.1.
// Change License: MPL-2.0 (see LICENSE).

package scheduler

import (
	"slices"
	"testing"

	swarmtypes "github.com/docker/docker/api/types/swarm"
	"github.com/microstacks/stack/block"
	"github.com/microstacks/stack/vector"
)

func TestCompareNoChanges(t *testing.T) {
	spec := swarmtypes.ServiceSpec{Annotations: swarmtypes.Annotations{Name: "vector"}}
	source := swarmtypes.Service{Spec: swarmtypes.ServiceSpec{Annotations: swarmtypes.Annotations{Labels: map[string]string{block.BLOCK: "block"}}}}
	current := vector.Instance{Block: "block", Service: swarmtypes.Service{Spec: spec}}
	changes := compare([]vector.Projection{{Address: "map/1", Source: &source, Vector: &current, Spec: &spec}})
	if len(changes) != 0 {
		t.Fatalf("compare returned %d changes, want 0", len(changes))
	}
}

func TestCompareMissingOrphanedAndChanged(t *testing.T) {
	desired := swarmtypes.ServiceSpec{Annotations: swarmtypes.Annotations{Name: "desired"}}
	actual := swarmtypes.ServiceSpec{Annotations: swarmtypes.Annotations{Name: "actual"}}
	source := swarmtypes.Service{Spec: swarmtypes.ServiceSpec{Annotations: swarmtypes.Annotations{Labels: map[string]string{block.BLOCK: "new"}}}}
	current := vector.Instance{Block: "old", Service: swarmtypes.Service{Spec: actual}}
	changes := compare([]vector.Projection{
		{Address: "map/1", Source: &source},
		{Address: "map/2", Vector: &current},
		{Address: "map/3", Source: &source, Vector: &current, Spec: &desired},
	})
	if len(changes) != 3 {
		t.Fatalf("compare returned %d changes, want 3", len(changes))
	}
	if changes[0].Status != "missing" || changes[1].Status != "orphaned" || changes[2].Status != "changed" {
		t.Fatalf("statuses = %q, %q, %q", changes[0].Status, changes[1].Status, changes[2].Status)
	}
	if changes[2].Reason != "revision" {
		t.Fatalf("reason = %q, want revision", changes[2].Reason)
	}
}

func TestCompareSpecChange(t *testing.T) {
	desired := swarmtypes.ServiceSpec{Annotations: swarmtypes.Annotations{Name: "vector", Labels: map[string]string{"version": "2"}}}
	actual := swarmtypes.ServiceSpec{Annotations: swarmtypes.Annotations{Name: "vector", Labels: map[string]string{"version": "1"}}}
	source := swarmtypes.Service{Spec: swarmtypes.ServiceSpec{Annotations: swarmtypes.Annotations{Labels: map[string]string{block.BLOCK: "block"}}}}
	current := vector.Instance{Block: "block", Service: swarmtypes.Service{Spec: actual}}
	changes := compare([]vector.Projection{{Address: "map/1", Source: &source, Vector: &current, Spec: &desired}})
	if len(changes) != 1 || changes[0].Reason != "spec" {
		t.Fatalf("changes = %#v", changes)
	}
	if len(changes[0].Details) != 1 || changes[0].Details[0].Field != "Labels.version" {
		t.Fatalf("details = %#v", changes[0].Details)
	}
}

func TestCompareIgnoresEngineDefaults(t *testing.T) {
	zero := uint64(0)
	desired := swarmtypes.ServiceSpec{
		TaskTemplate: swarmtypes.TaskSpec{
			ContainerSpec: &swarmtypes.ContainerSpec{},
			RestartPolicy: &swarmtypes.RestartPolicy{},
		},
		EndpointSpec: &swarmtypes.EndpointSpec{},
	}
	actual := swarmtypes.ServiceSpec{
		TaskTemplate: swarmtypes.TaskSpec{
			ContainerSpec: &swarmtypes.ContainerSpec{Isolation: "default"},
			RestartPolicy: &swarmtypes.RestartPolicy{MaxAttempts: &zero},
			Runtime:       "container",
		},
		EndpointSpec: &swarmtypes.EndpointSpec{Mode: swarmtypes.ResolutionModeVIP},
	}
	source := swarmtypes.Service{Spec: swarmtypes.ServiceSpec{Annotations: swarmtypes.Annotations{Labels: map[string]string{block.BLOCK: "block"}}}}
	current := vector.Instance{Block: "block", Service: swarmtypes.Service{Spec: actual}}
	changes := compare([]vector.Projection{{Address: "map/1", Source: &source, Vector: &current, Spec: &desired}})
	if len(changes) != 0 {
		t.Fatalf("compare returned engine defaults as changes: %#v", changes)
	}
}

func TestCompareTracksConfigContentsNotSwarmIDs(t *testing.T) {
	spec := func(name, id string) swarmtypes.ServiceSpec {
		return swarmtypes.ServiceSpec{TaskTemplate: swarmtypes.TaskSpec{
			ContainerSpec: &swarmtypes.ContainerSpec{Configs: []*swarmtypes.ConfigReference{
				{ConfigName: name, ConfigID: id, File: &swarmtypes.ConfigReferenceFileTarget{Name: "/etc/config"}},
			}},
		}}
	}
	source := swarmtypes.Service{Spec: spec("content-v1", "")}
	desired := source.Spec
	running := vector.Instance{Service: swarmtypes.Service{Spec: spec("content-v1", "swarm-id")}}
	projections := []vector.Projection{{Address: "map/1", Source: &source, Vector: &running, Spec: &desired}}
	if changes := compare(projections); len(changes) != 0 {
		t.Fatalf("Swarm config ID caused drift: %v", changes)
	}
	desired = spec("content-v2", "")
	if changes := compare(projections); len(changes) != 1 {
		t.Fatalf("config content change was not reported: %v", changes)
	}
}

func TestDetailsPreserveFieldPaths(t *testing.T) {
	desired := []byte(`{"args":["start","new"],"labels":[{"key":"b","value":"new"},{"key":"a","value":"same"}],"mounts":[{"target":"/data","source":"new"}],"absent":null,"size":9007199254740993}`)
	actual := []byte(`{"args":["start","old"],"labels":[{"key":"a","value":"same"},{"key":"b","value":"old"}],"mounts":[{"target":"/data","source":"old"}],"size":9007199254740992}`)
	want := []Detail{
		{Field: "args[1]", Block: "new", Vector: "old"},
		{Field: "labels.b.value", Block: "new", Vector: "old"},
		{Field: "mounts./data.source", Block: "new", Vector: "old"},
		{Field: "size", Block: "9007199254740993", Vector: "9007199254740992"},
	}
	if got := details(desired, actual); !slices.Equal(got, want) {
		t.Fatalf("details = %+v, want %+v", got, want)
	}
}
