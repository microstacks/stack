// Copyright 2026 Infranet Technologies, PBC
// Author: Ashish Thakwani
// SPDX-License-Identifier: BUSL-1.1
// Change Date: Four years after first public distribution of this version under BUSL-1.1.
// Change License: MPL-2.0 (see LICENSE).

package block

// Relative is the default component path mode: route prefixes are stripped so
// the container sees its mount point as /.
//
// Prefix controls what is stripped:
//   - empty (default): strip the component's own mount path automatically
//   - any other value: strip that exact prefix instead
//
// Absolute mode preserves the full incoming path.
type Relative struct {
	Prefix string // custom prefix to strip; empty = use mount path
}

func (relative Relative) Apply(target Block) (Block, error) {
	target.spec().Mode = "relative"
	if relative.Prefix == "" {
		target.spec().Prefix = "auto"
	} else {
		target.spec().Prefix = relative.Prefix
	}
	return target, nil
}

type Absolute struct{}

func (absolute Absolute) Apply(target Block) (Block, error) {
	target.spec().Mode = "absolute"
	target.spec().Prefix = ""
	return target, nil
}
