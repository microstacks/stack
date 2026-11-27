// Copyright 2026 Infranet Technologies, PBC
// Author: Ashish Thakwani
// SPDX-License-Identifier: BUSL-1.1
// Change Date: Four years after first public distribution of this version under BUSL-1.1.
// Change License: MPL-2.0 (see LICENSE).

package vector

import (
	"testing"
)

func TestAdvertiseUsesEdgeAssignmentForWildcard(t *testing.T) {
	if got := advertise("0.0.0.0"); got != "edge assigned address" {
		t.Fatalf("advertise() = %q, want edge assigned address", got)
	}
	if got := advertise("127.2.3.4"); got != "127.2.3.4" {
		t.Fatalf("advertise() = %q, want explicit address", got)
	}
}
