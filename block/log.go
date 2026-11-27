// Copyright 2026 Infranet Technologies, PBC
// Author: Ashish Thakwani
// SPDX-License-Identifier: BUSL-1.1
// Change Date: Four years after first public distribution of this version under BUSL-1.1.
// Change License: MPL-2.0 (see LICENSE).

package block

import (
	"fmt"
	"log"
	"os"
	"runtime"
	"strings"
)

func debug(format string, args ...interface{}) {
	if os.Getenv("DEBUG") == "true" {
		// Import runtime if not already imported
		// runtime.Caller(1) gives the caller of this function
		// runtime.Caller(2) gives the caller of the caller, etc.
		// Here, 1 is enough to show the call site in Assign
		// If you want the call site of Assign, use 2
		// We'll use 1 for now
		// Note: This function should be moved to a common place if reused elsewhere
		// and runtime should be imported at the top: import "runtime"
		_, file, line, ok := runtime.Caller(1)
		if !ok {
			file = "unknown"
			line = 0
		}
		// Only use the file name, not the full path
		prefix := fmt.Sprintf("%15s:%03d: ", file[strings.LastIndex(file, "/")+1:], line)
		log.Printf(prefix+format, args...)
	}
}
