// Copyright 2026 Infranet Technologies, PBC
// Author: Ashish Thakwani
// SPDX-License-Identifier: BUSL-1.1
// Change Date: Four years after first public distribution of this version under BUSL-1.1.
// Change License: MPL-2.0 (see LICENSE).

package scheduler

import (
	"strings"
	"testing"

	"github.com/microstacks/stack/hub"
	"github.com/microstacks/stack/vector"
)

func TestStageRequiresBlockStack(t *testing.T) {
	_, err := (Scheduler{}).Stage(hub.Stack{})
	if err == nil || !strings.Contains(err.Error(), "Block Stack is required") {
		t.Fatalf("Stage error = %v", err)
	}
}

func TestScaleRequiresBlockStack(t *testing.T) {
	err := (Scheduler{}).Scale("example.local/redis")
	if err == nil || !strings.Contains(err.Error(), "Block Stack is required") {
		t.Fatalf("Scale error = %v", err)
	}
}

func TestProjectRequiresBlockStack(t *testing.T) {
	_, err := (Scheduler{}).Project(vector.Map{})
	if err == nil || !strings.Contains(err.Error(), "Block Stack is required") {
		t.Fatalf("Project error = %v", err)
	}
}

func TestUpgradeRequiresBlockStack(t *testing.T) {
	err := (Scheduler{}).Upgrade("example.local/1")
	if err == nil || !strings.Contains(err.Error(), "Block Stack is required") {
		t.Fatalf("Upgrade error = %v", err)
	}
}

func TestOptionsNormalizeValues(t *testing.T) {
	settings := request{}
	for _, option := range []Option{
		Name(" example.local "),
		Address(" 127.0.0.1 "),
		Domain(" example.local. "),
		Endpoint(" tcp://127.0.0.1:2375 "),
	} {
		option(&settings)
	}
	if settings.name != "example.local" || settings.address != "127.0.0.1" ||
		settings.domain != "example.local." || settings.endpoint != "tcp://127.0.0.1:2375" {
		t.Fatalf("unexpected settings: %#v", settings)
	}
}

func TestNodeNormalizesSelector(t *testing.T) {
	settings := placement{}
	Node(" worker-1 ")(&settings)
	if settings.node != "worker-1" {
		t.Fatalf("node = %q, want worker-1", settings.node)
	}
}
