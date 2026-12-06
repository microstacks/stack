// Copyright 2026 Infranet Technologies, PBC
// Author: Ashish Thakwani
// SPDX-License-Identifier: BUSL-1.1
// Change Date: Four years after first public distribution of this version under BUSL-1.1.
// Change License: MPL-2.0 (see LICENSE).

package vector

import (
	"testing"
)

func TestAdvertise(t *testing.T) {
	for _, test := range []struct{ address, domain, want string }{
		{"", "demo.microstacks.local", "edge assigned address"},
		{"0.0.0.0", "demo.microstacks.local", "edge assigned address"},
		{"0.0.0.0", "", "0.0.0.0"},
		{"127.2.3.4", "", "127.2.3.4"},
	} {
		if got := advertise(test.address, test.domain); got != test.want {
			t.Errorf("advertise(%q, %q) = %q, want %q", test.address, test.domain, got, test.want)
		}
	}
}
