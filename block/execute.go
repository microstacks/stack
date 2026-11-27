// Copyright 2026 Infranet Technologies, PBC
// Author: Ashish Thakwani
// SPDX-License-Identifier: BUSL-1.1
// Change Date: Four years after first public distribution of this version under BUSL-1.1.
// Change License: MPL-2.0 (see LICENSE).

package block

import "fmt"

const (
	COMMAND = "com.microstacks.block.command"
	ARGS    = "com.microstacks.block.args"
)

type Execute struct {
	Command []string
	Args    []string
}

func (execute Execute) String() string {
	return fmt.Sprintf("[%s %s]", execute.Command, execute.Args)
}

func (execute Execute) Apply(B Block) (Block, error) {
	debug("[%s] Setting Command %s\n", B.spec().Hash, execute.String())

	if execute.Command != nil {
		B.spec().Command = execute.Command
	}

	if execute.Args != nil {
		B.spec().Args = execute.Args
	}

	return B, nil
}

// Add method for Cmd
func (execute Execute) Add() Modify {
	return func(B Block) (Block, error) {
		return execute.Apply(B)
	}
}
