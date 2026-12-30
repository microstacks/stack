// Copyright 2026 Infranet Technologies, PBC
// Author: Ashish Thakwani
// SPDX-License-Identifier: BUSL-1.1
// Change Date: Four years after first public distribution of this version under BUSL-1.1.
// Change License: MPL-2.0 (see LICENSE).

package docker

import (
	"context"
	"fmt"
	"strings"

	"github.com/docker/docker/api/types/container"
	"github.com/docker/docker/api/types/mount"
	swarmtypes "github.com/docker/docker/api/types/swarm"
	engine "github.com/docker/docker/client"
	"github.com/microstacks/stack/block"
)

type swarm struct {
	backend *engine.Client
}

// Spec builds a swarm service specification from block
func (cluster swarm) Spec(instance block.Block) (swarmtypes.ServiceSpec, error) {
	config := instance.Inspect()
	name := resource(instance)
	configs, err := configReferences(config.Configs)
	if err != nil {
		return swarmtypes.ServiceSpec{}, err
	}

	// Build labels. Block identity remains deterministic, while runtime label
	// keys that need uniqueness use the Docker service name.
	labels := map[string]string{}
	containerLabels := map[string]string{}
	for key, value := range config.Labels {
		if name != config.Hash && strings.HasPrefix(key, "traefik.") {
			key = strings.ReplaceAll(key, config.Hash, name)
			value = strings.ReplaceAll(value, config.Hash, name)
		}
		labels[key] = value
	}
	for key, value := range config.ContainerLabels {
		if name != config.Hash && strings.HasPrefix(key, "traefik.") {
			key = strings.ReplaceAll(key, config.Hash, name)
			value = strings.ReplaceAll(value, config.Hash, name)
		}
		containerLabels[key] = value
	}
	labels[block.COMMAND] = join(config.Command, ",")
	labels[block.ARGS] = join(config.Args, ",")
	labels[block.BLOCK] = config.Hash
	labels[block.MODE] = block.Normalize(config.Mode)
	labels[block.PATH] = config.Path
	labels[block.RANK] = format(config.Rank)
	labels[block.TYPE] = config.Type

	if config.Link != nil {
		labels[block.LINK] = config.Link.Inspect().Hash
	}
	if config.Parent != nil {
		labels[block.PARENT] = config.Parent.Inspect().Path
	}
	delete(labels, block.BRIDGE)
	// Pin Traefik to the domain's private network VIP, overriding the gateway's
	// global --providers.swarm.network flag. Component blocks participate in
	// route traffic; service blocks are backend-only.
	// The label key comes from the gateway image (com.microstacks.network).
	if config.Type == block.COMPONENT && config.Network != "" && config.Gateway != nil {
		if key := config.Gateway.Inspect().Labels[block.ROUTING]; key != "" {
			labels[key] = config.Network
		}
	}

	// Build environment variables
	envs := []string{fmt.Sprintf("%s=%s", block.TYPE, config.Type)}
	if address, err := instance.Address(); err == nil && strings.TrimSpace(address) != "" {
		if config.Type == block.GATEWAY {
			if domain := setting(config.Envs, "DOMAIN"); domain != "" {
				address = domain
			}
		}
		envs = append(envs, fmt.Sprintf("%s=%s", BLOCKPATH, strings.TrimSuffix(strings.TrimSpace(address), ".")))
	}
	// Every vector observes structural binding changes through the manager API.
	// The endpoint is control-plane only; dependency traffic uses the selected
	// provider address directly.
	if endpoint, err := (Docker{backend: cluster.backend}).manager(); err == nil {
		envs = append(envs, fmt.Sprintf("%s=%s", SWARM, endpoint))
	}
	for _, env := range config.Envs {
		envs = append(envs, env.String())
	}
	envs = environment(envs, block.MODE, labels[block.MODE])

	// Build mounts
	mounts := []mount.Mount{OverlayReadOnlyMount(OVERLAYDIR)}
	for _, volume := range config.Volumes {
		mountType := mount.Type(volume.Type)
		if mountType == "" {
			// Infer type from source: absolute path = bind mount, name = named volume
			if strings.HasPrefix(volume.Source, "/") {
				mountType = mount.TypeBind
			} else {
				mountType = mount.TypeVolume
			}
		}
		if mountType == mount.TypeVolume && volume.Source == OVERLAYVOLUME {
			mounts = append(mounts, OverlayReadOnlyMount(volume.Target))
			continue
		}
		mounts = append(mounts, mount.Mount{
			Type:     mountType,
			Source:   volume.Source,
			Target:   volume.Target,
			ReadOnly: volume.ReadOnly,
		})
	}
	if config.Type == block.GATEWAY && !mounted(mounts, SOCKET) {
		mounts = append(mounts, mount.Mount{
			Type:   mount.TypeBind,
			Source: SOCKET,
			Target: SOCKET,
		})
	}
	// Build endpoint environment. Gateways stay private inside the vector;
	// public ingress belongs to the edge container so multiple domains can share
	// one node.
	var ports []swarmtypes.PortConfig
	for _, endpoint := range config.Endpoints {
		envs = append(envs, endpoint.String())
	}
	if config.Type != block.GATEWAY && config.Gateway != nil {
		if address := setting(config.Gateway.Inspect().Envs, EDGEADDR); address != "" {
			envs = environment(envs, EDGEADDR, address)
		}
	}

	// Gateways run under the same supervisor as other blocks so they can serve
	// DNS, tunnels, and endpoint imports while the gateway process runs.
	command := []string{OVERLAY, "-D"}
	var args []string
	if len(config.Command) > 0 || len(config.Args) > 0 {
		args = append(config.Command, config.Args...)
		args = unwrap(args)
	} else {
		// No command was explicitly set: fall back to the image's own
		// Entrypoint + Cmd so the container runs its default process.
		if cluster.backend != nil {
			img, _, err := cluster.backend.ImageInspectWithRaw(context.Background(), config.Image.String())
			if err == nil {
				args = append(img.Config.Entrypoint, img.Config.Cmd...)
				args = unwrap(args)
			}
		}
	}

	var networks []swarmtypes.NetworkAttachmentConfig
	if config.Network != "" {
		networks = append(networks, swarmtypes.NetworkAttachmentConfig{Target: config.Network, Aliases: []string{IDENTITY}})
	}
	if config.Bridge != "" {
		if config.Bridge != config.Network {
			networks = append(networks, swarmtypes.NetworkAttachmentConfig{Target: config.Bridge, Aliases: []string{BRIDGED}})
		}
	}

	resource := "com.microstacks.block." + name

	resources := &swarmtypes.ResourceRequirements{
		Reservations: &swarmtypes.Resources{
			GenericResources: []swarmtypes.GenericResource{
				{
					DiscreteResourceSpec: &swarmtypes.DiscreteGenericResource{
						Kind:  resource,
						Value: 1,
					},
				},
			},
		},
	}
	mode := swarmtypes.ServiceMode{
		Replicated: &swarmtypes.ReplicatedService{
			Replicas: &config.Replicas,
		},
	}
	health := health(config.Health)

	restartPolicy := restart(config.Labels)

	// Build service spec
	spec := swarmtypes.ServiceSpec{
		Annotations: swarmtypes.Annotations{
			Name:   name,
			Labels: labels,
		},
		TaskTemplate: swarmtypes.TaskSpec{
			ContainerSpec: &swarmtypes.ContainerSpec{
				Command:     command,
				Args:        args,
				Image:       config.Image.String(),
				Labels:      containerLabels,
				Env:         envs,
				Mounts:      mounts,
				Configs:     configs,
				Groups:      groups(config.Type),
				Healthcheck: health,
			},
			Networks: networks,
			LogDriver: &swarmtypes.Driver{
				Name: "json-file",
				Options: map[string]string{
					"max-size": "10m",
					"max-file": "3",
				},
			},
			RestartPolicy: restartPolicy,
			// Generic resource reservation: each replica consumes 1 runtime-scoped
			// unit. The scheduler only considers nodes that have this resource
			// (set by snap), so no separate placement label or constraint is required.
			Resources: resources,
		},
		EndpointSpec: &swarmtypes.EndpointSpec{
			Ports: ports,
		},
		Mode: mode,
	}

	// Gateway tasks use edge DNS for outside-facing names. Regular blocks
	// keep application DNS on their own Overlay loopback listener.
	if config.Type == block.GATEWAY {
		dnsAddress := setting(config.Envs, EDGEADDR)
		if dnsAddress != "" {
			spec.TaskTemplate.ContainerSpec.DNSConfig = &swarmtypes.DNSConfig{
				Nameservers: []string{dnsAddress},
			}
			spec.TaskTemplate.ContainerSpec.Env = append(
				spec.TaskTemplate.ContainerSpec.Env,
				fmt.Sprintf("DNS=%s", dnsAddress),
			)
		}
	} else if config.Gateway != nil {
		spec.TaskTemplate.ContainerSpec.Env = append(
			spec.TaskTemplate.ContainerSpec.Env,
			"DNS=127.0.0.1",
		)
	}

	return spec, nil
}

func restart(labels map[string]string) *swarmtypes.RestartPolicy {
	if labels[block.RESTART] == block.RESTART_NONE {
		return &swarmtypes.RestartPolicy{
			Condition: swarmtypes.RestartPolicyConditionNone,
		}
	}
	return &swarmtypes.RestartPolicy{
		Condition: swarmtypes.RestartPolicyConditionAny,
	}
}

func health(health block.Health) *container.HealthConfig {
	if !health.Disabled {
		return nil
	}
	return &container.HealthConfig{
		Test: []string{"NONE"},
	}
}

// join concatenates strings with a separator
func join(strings []string, separator string) string {
	result := ""
	for index, value := range strings {
		if index > 0 {
			result += separator
		}
		result += value
	}
	return result
}

// format converts uint64 to string
func format(number uint64) string {
	return fmt.Sprintf("%d", number)
}

func mounted(mounts []mount.Mount, target string) bool {
	for _, candidate := range mounts {
		if candidate.Target == target {
			return true
		}
	}
	return false
}

func groups(kind string) []string {
	if kind != block.GATEWAY {
		return nil
	}
	return []string{"0", "111", "998", "999"}
}

func unwrap(args []string) []string {
	if len(args) < 2 {
		return args
	}
	if args[0] != OVERLAY && args[0] != "/bin/overlay" {
		return args
	}
	if args[1] != "-D" {
		return args
	}
	return args[2:]
}

func environment(envs []string, key, value string) []string {
	prefix := key + "="
	next := make([]string, 0, len(envs)+1)
	found := false
	for _, env := range envs {
		if strings.HasPrefix(env, prefix) {
			if !found {
				next = append(next, prefix+value)
				found = true
			}
			continue
		}
		next = append(next, env)
	}
	if !found {
		next = append(next, prefix+value)
	}
	return next
}
