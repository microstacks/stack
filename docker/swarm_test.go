// Copyright 2026 Infranet Technologies, PBC
// Author: Ashish Thakwani
// SPDX-License-Identifier: BUSL-1.1
// Change Date: Four years after first public distribution of this version under BUSL-1.1.
// Change License: MPL-2.0 (see LICENSE).

package docker

import (
	"slices"
	"testing"

	swarmtypes "github.com/docker/docker/api/types/swarm"
	"github.com/microstacks/stack/block"
)

func TestSwarmPolicies(t *testing.T) {
	source := block.New(block.Image{Name: "alpine", Version: "3.22"}, block.Kind(block.SERVICE), block.Path("/worker"))
	for _, sample := range []struct {
		name    string
		health  bool
		restart string
		policy  swarmtypes.RestartPolicyCondition
	}{
		{name: "ImageHealthcheckAndRestart", policy: swarmtypes.RestartPolicyConditionAny},
		{name: "DisabledHealthcheck", health: true, policy: swarmtypes.RestartPolicyConditionAny},
		{name: "OneShot", restart: block.RESTART_NONE, policy: swarmtypes.RestartPolicyConditionNone},
	} {
		t.Run(sample.name, func(t *testing.T) {
			instance, err := (block.Health{Disabled: sample.health}).Apply(source)
			if err != nil {
				t.Fatal(err)
			}
			if sample.restart != "" {
				instance, err = (block.Label{Key: block.RESTART, Value: sample.restart}).Apply(instance)
				if err != nil {
					t.Fatal(err)
				}
			}
			spec, err := (Docker{}).Spec(instance)
			if err != nil {
				t.Fatal(err)
			}
			health := spec.TaskTemplate.ContainerSpec.Healthcheck
			if sample.health && (health == nil || !slices.Equal(health.Test, []string{"NONE"})) || !sample.health && health != nil {
				t.Fatalf("healthcheck = %#v, disabled = %t", health, sample.health)
			}
			if policy := spec.TaskTemplate.RestartPolicy; policy == nil || policy.Condition != sample.policy {
				t.Fatalf("restart policy = %#v, want %q", policy, sample.policy)
			}
		})
	}
}

func TestSwarmEntrypoint(t *testing.T) {
	for _, sample := range []struct {
		name    string
		command []string
		want    []string
	}{
		{name: "StockImage", command: []string{"caddy", "run"}, want: []string{"caddy", "run"}},
		{name: "SharedExecutable", command: []string{OVERLAY, "-D", "caddy", "run"}, want: []string{"caddy", "run"}},
		{name: "ImageExecutable", command: []string{"/bin/overlay", "-D", "caddy", "run"}, want: []string{"caddy", "run"}},
	} {
		t.Run(sample.name, func(t *testing.T) {
			gateway := block.New(block.Image{Name: "caddy", Version: "2"}, block.Kind(block.GATEWAY), block.Path("/router"))
			gateway, err := (block.Execute{Command: sample.command}).Apply(gateway)
			if err != nil {
				t.Fatal(err)
			}
			spec, err := (Docker{}).Spec(gateway)
			if err != nil {
				t.Fatal(err)
			}
			container := spec.TaskTemplate.ContainerSpec
			if !slices.Equal(container.Command, []string{OVERLAY, "-D"}) || !slices.Equal(container.Args, sample.want) {
				t.Fatalf("entrypoint = %v %v, want one wrapper followed by %v", container.Command, container.Args, sample.want)
			}
			if !mounted(container.Mounts, SOCKET) || !mounted(container.Mounts, OVERLAYDIR) {
				t.Fatalf("router mounts = %v, want Docker socket and runtime volume", container.Mounts)
			}
		})
	}
}

func TestSwarmReadOnlyVolume(t *testing.T) {
	instance := block.New(block.Image{Name: "caddy", Version: "2"}, block.Kind(block.GATEWAY), block.Path("/router"))
	instance, err := (block.Volume{Source: "microstacks-local-tls", Target: "/run/microstacks/tls", ReadOnly: true}).Apply(instance)
	if err != nil {
		t.Fatal(err)
	}
	spec, err := (Docker{}).Spec(instance)
	if err != nil {
		t.Fatal(err)
	}
	mounts := spec.TaskTemplate.ContainerSpec.Mounts
	if shared := mounts[0]; shared.Source != OVERLAYVOLUME || !shared.ReadOnly ||
		shared.VolumeOptions == nil || !shared.VolumeOptions.NoCopy {
		t.Fatalf("shared Overlay mount = %#v, want read-only without copy-up", shared)
	}
	got := mounts[1]
	if got.Source != "microstacks-local-tls" || got.Target != "/run/microstacks/tls" || !got.ReadOnly {
		t.Fatalf("Caddy TLS mount = %#v", got)
	}
}

func TestSwarmKeepsOverlayReadOnlyAtAlternateMountPath(t *testing.T) {
	instance := block.New(block.Image{Name: "nginx", Version: "alpine"}, block.Kind(block.COMPONENT), block.Path("/app"))
	instance, err := block.Spec(
		block.Volume{Source: OVERLAYVOLUME, Target: "/runtime"},
		block.Volume{Source: "app-data", Target: "/data"},
	).Apply(instance)
	if err != nil {
		t.Fatal(err)
	}
	spec, err := (Docker{}).Spec(instance)
	if err != nil {
		t.Fatal(err)
	}
	mounts := spec.TaskTemplate.ContainerSpec.Mounts
	if len(mounts) != 3 {
		t.Fatalf("mounts = %#v", mounts)
	}
	for _, shared := range mounts[:2] {
		if shared.Source != OVERLAYVOLUME || !shared.ReadOnly || shared.VolumeOptions == nil || !shared.VolumeOptions.NoCopy {
			t.Fatalf("shared Overlay mount = %#v, want read-only without copy-up", shared)
		}
	}
	if data := mounts[2]; data.Source != "app-data" || data.ReadOnly {
		t.Fatalf("application data mount = %#v, want writable app-data volume", data)
	}
}

func TestSwarmEndpoints(t *testing.T) {
	for _, sample := range []struct {
		name     string
		template block.Template
		mode     string
	}{
		{name: "RelativeByDefault", mode: "relative"},
		{name: "Absolute", template: block.Absolute{}, mode: "absolute"},
	} {
		t.Run(sample.name, func(t *testing.T) {
			instance := block.New(block.Image{Name: "nginx", Version: "alpine"}, block.Kind(block.COMPONENT), block.Path("/api"))
			templates := []block.Template{
				block.Endpoint{Protocol: "tcp", Port: 80},
				block.ContainerLabel{Key: "example.container", Value: "api"},
			}
			if sample.template != nil {
				templates = append(templates, sample.template)
			}
			instance, err := block.Spec(templates...).Apply(instance)
			if err != nil {
				t.Fatal(err)
			}
			spec, err := (Docker{}).Spec(instance)
			if err != nil {
				t.Fatal(err)
			}
			container := spec.TaskTemplate.ContainerSpec
			if spec.EndpointSpec == nil || len(spec.EndpointSpec.Ports) != 0 {
				t.Fatalf("endpoints = %#v, want no published ports", spec.EndpointSpec)
			}
			if !slices.Contains(container.Env, "com.microstacks.block.endpoint.tcp.80=") {
				t.Fatalf("private endpoint not present in environment: %v", container.Env)
			}
			if spec.Labels[block.MODE] != sample.mode || !slices.Contains(container.Env, block.MODE+"="+sample.mode) {
				t.Fatalf("routing mode = %q, environment = %v, want %q", spec.Labels[block.MODE], container.Env, sample.mode)
			}
			if container.Labels["example.container"] != "api" {
				t.Fatalf("explicit container label not present: %v", container.Labels)
			}
		})
	}
}
