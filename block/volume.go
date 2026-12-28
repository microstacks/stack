// Copyright 2026 Infranet Technologies, PBC
// Author: Ashish Thakwani
// SPDX-License-Identifier: BUSL-1.1
// Change Date: Four years after first public distribution of this version under BUSL-1.1.
// Change License: MPL-2.0 (see LICENSE).

package block

import (
	"fmt"

	"github.com/docker/docker/api/types/mount"
)

// mount provides namespace for volume types
var Mount = struct {
	Bind   string
	Volume string
}{
	Bind:   string(mount.TypeBind),
	Volume: string(mount.TypeVolume),
}

// Volume represents a mounted volume
type Volume struct {
	Type     string
	Source   string
	Target   string
	ReadOnly bool `json:"readOnly,omitempty"`
}

func (volume Volume) String() string {
	return fmt.Sprintf("%s:%s", volume.Source, volume.Target)
}

// Assign method for Volume
func (volume Volume) Apply(B Block) (Block, error) {
	debug("[%s] Adding Volume %s\n", B.spec().Hash, volume.String())
	Dump(B.spec().Volumes)
	for _, v := range B.spec().Volumes {
		if v.Target == volume.Target {
			return B, fmt.Errorf("Volume already exists")
		}
	}
	B.spec().Volumes = append(B.spec().Volumes, volume)
	return B, nil
}

// Add method to return a block.Modifyat adds an volume to the Docker
func (volume Volume) Add() Modify {
	return func(B Block) (Block, error) {
		return volume.Apply(B)
	}
}

// Remove method to return a block.Modify function that removes an volume from the Docker
func (volume Volume) Remove() Modify {
	return func(B Block) (Block, error) {
		for i, v := range B.spec().Volumes {
			if volume.Source == v.Source && volume.Target == v.Target {
				B.spec().Volumes = append(B.spec().Volumes[:i], B.spec().Volumes[i+1:]...)
				return B, nil
			}
		}
		return B, fmt.Errorf("volume %s:%s not found", volume.Source, volume.Target)
	}
}
