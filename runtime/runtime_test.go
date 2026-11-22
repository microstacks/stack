// Copyright 2026 Infranet, PBC
// Author: Ashish Thakwani
// SPDX-License-Identifier: BUSL-1.1
// Change Date: Four years after first public distribution of this version under BUSL-1.1.
// Change License: MPL-2.0 (see LICENSE).

package runtime

import (
	"strings"
	"testing"

	"github.com/microstacks/stack/hub"
)

func TestScheduleRequiresBlockStack(t *testing.T) {
	_, err := (Runtime{}).Schedule(hub.Stack{})
	if err == nil || !strings.Contains(err.Error(), "Block Stack is required") {
		t.Fatalf("Schedule error = %v", err)
	}
}

func TestOptionsNormalizeValues(t *testing.T) {
	settings := request{}
	for _, option := range []Option{
		Name(" example.local "),
		Address(" 127.0.0.1 "),
		Domain(" example.local. "),
		Manager(" tcp://127.0.0.1:2375 "),
	} {
		option(&settings)
	}
	if settings.name != "example.local" || settings.address != "127.0.0.1" ||
		settings.domain != "example.local." || settings.manager != "tcp://127.0.0.1:2375" {
		t.Fatalf("unexpected settings: %#v", settings)
	}
}
