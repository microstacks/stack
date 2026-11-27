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

	"github.com/k0kubun/pp/v3"
)

// Extracts function name while removing the first package
func clean(name string) string {
	// Example: "service.Service.Import" → "Service.Import"
	// Example: "main.main" → "main"

	parts := strings.Split(name, ".")
	if len(parts) > 2 {
		return strings.Join(parts[1:], ".") // Remove first package name
	}
	return name // Fallback for simple function names
}

func stack(limit int) string {
	pc := make([]uintptr, limit)            // Buffer to store function calls
	n := runtime.Callers(3, pc)             // Skip `runtime.Callers` and `StackTrace` itself
	frames := runtime.CallersFrames(pc[:n]) // Convert to function frames

	var trace []string
	for {
		frame, more := frames.Next()
		funcName := clean(frame.Function)
		line := frame.Line

		// Extract only the function name (without package)
		parts := strings.Split(funcName, "/")
		funcName = parts[len(parts)-1] // Get last part (actual function name)

		// Append to stack trace in `func:line ->` format
		trace = append(trace, fmt.Sprintf("%s:%d", funcName, line))

		if !more {
			break
		}
	}

	// Remove last 2 frames if there are enough entries
	if len(trace) > 2 {
		trace = trace[:len(trace)-2]
	}

	// Reverse the order of function calls
	for i, j := 0, len(trace)-1; i < j; i, j = i+1, j-1 {
		trace[i], trace[j] = trace[j], trace[i]
	}

	// Return compressed format: func1:23 -> func2:45 -> func3:67 ->
	return strings.Join(trace, "/")
}

func Dump(variable interface{}) {
	if os.Getenv("DUMP") == "true" {
		log.Printf("%s\n", stack(10))
		logger := pp.New()
		logger.Println(variable)
	}
}
