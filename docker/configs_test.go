// Copyright 2026 Infranet Technologies, PBC
// SPDX-License-Identifier: BUSL-1.1

package docker

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/docker/docker/api/types"
	swarmtypes "github.com/docker/docker/api/types/swarm"
	"github.com/docker/docker/errdefs"
	"github.com/microstacks/stack/block"
)

func TestSpecReferencesReadOnlyConfig(t *testing.T) {
	file := block.FileConfig{Source: "./app.json", Target: "/etc/app.json", Data: []byte("{}")}
	instance, err := file.Apply(block.New(block.From("alpine")))
	if err != nil {
		t.Fatal(err)
	}
	spec, err := (Docker{}).Spec(instance)
	if err != nil {
		t.Fatal(err)
	}
	refs := spec.TaskTemplate.ContainerSpec.Configs
	if len(refs) != 1 || refs[0].ConfigID != "" || refs[0].ConfigName != configName(file.Data) ||
		refs[0].File.Name != file.Target || refs[0].File.Mode != 0444 {
		t.Fatalf("incorrect read-only reference: %+v", refs)
	}
}

type memoryConfigs struct {
	existing swarmtypes.Config
	creates  int
	race     bool
}

func (store *memoryConfigs) ConfigInspectWithRaw(_ context.Context, name string) (swarmtypes.Config, []byte, error) {
	if store.existing.Spec.Name != name {
		return swarmtypes.Config{}, nil, errdefs.NotFound(errors.New("not found"))
	}
	return store.existing, nil, nil
}

func (store *memoryConfigs) ConfigCreate(_ context.Context, spec swarmtypes.ConfigSpec) (types.ConfigCreateResponse, error) {
	store.creates++
	store.existing = swarmtypes.Config{ID: "config-id", Spec: spec}
	if store.race {
		return types.ConfigCreateResponse{}, errdefs.Conflict(errors.New("name already exists"))
	}
	return types.ConfigCreateResponse{ID: store.existing.ID}, nil
}

func TestEnsureConfigCreatesReusesAndChecksContent(t *testing.T) {
	for _, race := range []bool{false, true} {
		store := &memoryConfigs{race: race}
		ctx := context.Background()
		data := []byte("app config")
		name := configName(data)
		for i := 0; i < 2; i++ {
			if id, err := ensureConfig(ctx, store, name, data); err != nil || id != "config-id" {
				t.Fatalf("ensure config: id=%q error=%v", id, err)
			}
		}
		if store.creates != 1 || store.existing.Spec.Labels[configLabel] != "true" {
			t.Fatalf("config was not reused: %+v", store)
		}
		store.existing.Spec.Data = []byte("different config")
		if _, err := ensureConfig(ctx, store, name, data); err == nil || !strings.Contains(err.Error(), "does not match") {
			t.Fatalf("expected config conflict, got %v", err)
		}
	}
}
