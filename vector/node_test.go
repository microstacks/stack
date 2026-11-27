// Copyright 2026 Infranet Technologies, PBC
// Author: Ashish Thakwani
// SPDX-License-Identifier: BUSL-1.1
// Change Date: Four years after first public distribution of this version under BUSL-1.1.
// Change License: MPL-2.0 (see LICENSE).

package vector

import (
	"reflect"
	"testing"

	swarmtypes "github.com/docker/docker/api/types/swarm"
)

func TestOwnsNodeIdentity(t *testing.T) {
	node := swarmtypes.Node{
		ID:          "node-id",
		Description: swarmtypes.NodeDescription{Hostname: "Worker-One"},
		Status:      swarmtypes.NodeStatus{Addr: "10.45.0.2"},
	}
	for _, selector := range []string{"node-id", "worker-one", "10.45.0.2"} {
		if !owns(node, selector) {
			t.Fatalf("node does not own selector %q", selector)
		}
	}
	if owns(node, "worker-two") {
		t.Fatal("node unexpectedly owns worker-two")
	}
}

func TestEndpointsPreferNodeLabel(t *testing.T) {
	node := swarmtypes.Node{
		Spec: swarmtypes.NodeSpec{Annotations: swarmtypes.Annotations{Labels: map[string]string{
			NodeEndpointLabel: "tcp://127.0.0.1:6784",
		}}},
		Status: swarmtypes.NodeStatus{Addr: "10.45.0.2"},
	}
	expected := []string{
		"tcp://127.0.0.1:6784",
		"tcp://worker-one:2375",
		"tcp://10.45.0.2:2375",
	}
	if actual := endpoints(node, "worker-one"); !reflect.DeepEqual(actual, expected) {
		t.Fatalf("endpoints = %#v, want %#v", actual, expected)
	}
}

func TestEndpointsSupportIPv6(t *testing.T) {
	node := swarmtypes.Node{Status: swarmtypes.NodeStatus{Addr: "2001:db8::10"}}
	expected := []string{"tcp://[2001:db8::10]:2375"}
	if actual := endpoints(node, "2001:db8::10"); !reflect.DeepEqual(actual, expected) {
		t.Fatalf("endpoints = %#v, want %#v", actual, expected)
	}
}
