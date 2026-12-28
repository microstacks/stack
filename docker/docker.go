// Copyright 2026 Infranet Technologies, PBC
// Author: Ashish Thakwani
// SPDX-License-Identifier: BUSL-1.1
// Change Date: Four years after first public distribution of this version under BUSL-1.1.
// Change License: MPL-2.0 (see LICENSE).

package docker

import (
	"github.com/docker/docker/api/types/mount"
	swarmtypes "github.com/docker/docker/api/types/swarm"
	engine "github.com/docker/docker/client"
	"github.com/microstacks/stack/block"
)

const (
	OVERLAY       = "/overlay/overlay"
	OVERLAYDIR    = "/overlay"
	OVERLAYVOLUME = "overlay"
	SOCKET        = "/var/run/docker.sock"
	HTTPPORT      = "com.microstacks.gateway.http.port"
	IDENTITY      = "com.microstacks.identity"
	BRIDGED       = "com.microstacks.bridge"
	SWARM         = "MICROSTACKS_SWARM_ENDPOINT"
	BLOCKPATH     = "com.microstacks.path"
	EDGEADDR      = "MICROSTACKS_EDGE_ADDRESS"
)

// OverlayReadOnlyMount exposes the shared runtime files without copying image contents into the volume.
func OverlayReadOnlyMount(target string) mount.Mount {
	return mount.Mount{
		Type:          mount.TypeVolume,
		Source:        OVERLAYVOLUME,
		Target:        target,
		ReadOnly:      true,
		VolumeOptions: &mount.VolumeOptions{NoCopy: true},
	}
}

type Docker struct {
	block.Block
	backend *engine.Client
}

// Spec projects a filesystem block into a runtime service specification.
func (client Docker) Spec(instance block.Block) (swarmtypes.ServiceSpec, error) {
	return (swarm{backend: client.backend}).Spec(instance)
}
