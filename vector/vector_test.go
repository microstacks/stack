// Copyright 2026 Infranet Technologies, PBC
// Author: Ashish Thakwani
// SPDX-License-Identifier: BUSL-1.1
// Change Date: Four years after first public distribution of this version under BUSL-1.1.
// Change License: MPL-2.0 (see LICENSE).

package vector

import "testing"

func TestVectorProperties(t *testing.T) {
	parent := build(
		Weight(70),
		Header{Key: "region", Value: "west"},
	)
	child, err := parent.Snap(
		Hostname("worker-1"),
		Status("running"),
		ID("container-1"),
	)
	if err != nil {
		t.Fatalf("Snap() returned error: %v", err)
	}
	state := child.Snapshot()
	if state.Weight != 70 {
		t.Fatalf("weight = %d, want 70", state.Weight)
	}
	if state.Headers["region"] != "west" {
		t.Fatalf("region = %q, want west", state.Headers["region"])
	}
	if state.Node != "worker-1" || state.Status != "running" || state.ID != "container-1" {
		t.Fatalf("deployment state = %#v", state)
	}
}

func TestRuntimeImplementsVector(t *testing.T) {
	var current Vector = Instance{Vector: build(Status("staged"))}
	if current.Snapshot().Status != "staged" {
		t.Fatalf("status = %q, want staged", current.Snapshot().Status)
	}
}
