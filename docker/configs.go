// Copyright 2026 Infranet Technologies, PBC
// SPDX-License-Identifier: BUSL-1.1

package docker

import (
	"bytes"
	"context"
	"crypto/sha256"
	"fmt"

	"github.com/docker/docker/api/types"
	swarmtypes "github.com/docker/docker/api/types/swarm"
	"github.com/docker/docker/errdefs"
	"github.com/microstacks/stack/block"
)

const configLabel = "com.microstacks.config"

func configName(data []byte) string {
	digest := sha256.Sum256(data)
	return fmt.Sprintf("microstacks-config-%x", digest[:20])
}

func configReferences(configs []block.FileConfig) ([]*swarmtypes.ConfigReference, error) {
	var references []*swarmtypes.ConfigReference
	for _, config := range configs {
		if config.Data == nil {
			return nil, fmt.Errorf("config %q has not been loaded from the stack source", config.Source)
		}
		references = append(references, &swarmtypes.ConfigReference{
			ConfigName: configName(config.Data),
			File: &swarmtypes.ConfigReferenceFileTarget{
				Name: config.Target, UID: "0", GID: "0", Mode: 0444,
			},
		})
	}
	return references, nil
}

// PrepareConfigs registers the immutable config payloads and fills in the
// Swarm IDs before a projected service is created or updated.
func (client Docker) PrepareConfigs(ctx context.Context, instance block.Block, spec *swarmtypes.ServiceSpec) error {
	files := instance.Inspect().Configs
	if len(files) == 0 {
		return nil
	}
	if client.backend == nil {
		return fmt.Errorf("Docker client is not initialized")
	}
	if spec.TaskTemplate.ContainerSpec == nil || len(spec.TaskTemplate.ContainerSpec.Configs) != len(files) {
		return fmt.Errorf("Swarm config references do not match the block")
	}
	for index, file := range files {
		reference := spec.TaskTemplate.ContainerSpec.Configs[index]
		id, err := ensureConfig(ctx, client.backend, reference.ConfigName, file.Data)
		if err != nil {
			return fmt.Errorf("prepare config %q: %w", file.Source, err)
		}
		reference.ConfigID = id
	}
	return nil
}

type configStore interface {
	ConfigInspectWithRaw(context.Context, string) (swarmtypes.Config, []byte, error)
	ConfigCreate(context.Context, swarmtypes.ConfigSpec) (types.ConfigCreateResponse, error)
}

func ensureConfig(ctx context.Context, store configStore, name string, data []byte) (string, error) {
	existing, _, err := store.ConfigInspectWithRaw(ctx, name)
	if errdefs.IsNotFound(err) {
		created, createErr := store.ConfigCreate(ctx, swarmtypes.ConfigSpec{
			Annotations: swarmtypes.Annotations{Name: name, Labels: map[string]string{configLabel: "true"}},
			Data:        data,
		})
		if !errdefs.IsConflict(createErr) {
			return created.ID, createErr
		}
		// Another deploy may have created the same content-addressed config.
		existing, _, err = store.ConfigInspectWithRaw(ctx, name)
	}
	if err != nil {
		return "", err
	}
	if existing.Spec.Name != name || existing.Spec.Templating != nil || !bytes.Equal(existing.Spec.Data, data) {
		return "", fmt.Errorf("existing Swarm config %q does not match the requested file", name)
	}
	return existing.ID, nil
}
