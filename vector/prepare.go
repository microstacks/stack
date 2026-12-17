// Copyright 2026 Infranet Technologies, PBC
// Author: Ashish Thakwani
// SPDX-License-Identifier: BUSL-1.1
// Change Date: Four years after first public distribution of this version under BUSL-1.1.
// Change License: MPL-2.0 (see LICENSE).

package vector

import (
	"context"
	"fmt"
	"net/netip"
	"os"
	"strings"

	"github.com/docker/docker/api/types"
	"github.com/docker/docker/api/types/container"
	"github.com/docker/docker/api/types/mount"
	"github.com/docker/docker/api/types/strslice"
	swarmtypes "github.com/docker/docker/api/types/swarm"
	"github.com/docker/docker/api/types/volume"
	dockerclient "github.com/docker/docker/client"
	"github.com/microstacks/stack/docker"
)

const (
	defaultOverlayImage = "microstacks/overlay@sha256:94a1e4094b44b918644f8fe00d7f762b9777ea3eb3f21e0e1d7c1d44a09020c5"
	hostOverlayName     = "microstacks-host-overlay"
	dnsBind             = "MICROSTACKS_DNS_BIND_ADDRESS"
	managerDNSEnv       = "MICROSTACKS_MANAGER_DNS"
)

// Prepare starts the runtime support on a native manager.
func (current Placement) Prepare() error {
	client := current.Manager
	if client.DaemonHost() != dockerclient.DefaultDockerHost || !strings.HasPrefix(client.DaemonHost(), "unix://") {
		return fmt.Errorf("native setup requires the local Docker socket")
	}
	if _, err := local(current.Context, client); err != nil {
		return err
	}
	discovery, err := managerDiscovery(current.Context, client)
	if err != nil {
		return err
	}
	return prepare(current.Context, client, client.DaemonHost(), discovery)
}

func managerDiscovery(ctx context.Context, client *dockerclient.Client) (string, error) {
	if address := strings.TrimSpace(os.Getenv(managerDNSEnv)); address != "" {
		if !privateDiscoveryAddress(address) {
			return "", fmt.Errorf("%s must be a private IPv4 address", managerDNSEnv)
		}
		return address, nil
	}
	info, err := client.Info(ctx)
	if err != nil {
		return "", fmt.Errorf("inspect Swarm manager for DNS discovery: %w", err)
	}
	if address := strings.TrimSpace(info.Swarm.NodeAddr); privateDiscoveryAddress(address) {
		return address, nil
	}
	// A single-node installation advertises loopback. Its bridge gateway is
	// reachable from the vectors without opening a listener on the public NIC.
	if info.Swarm.Nodes == 1 {
		bridge, err := client.NetworkInspect(ctx, "docker_gwbridge", types.NetworkInspectOptions{})
		if err != nil {
			return "", fmt.Errorf("inspect Swarm bridge for DNS discovery: %w", err)
		}
		for _, config := range bridge.IPAM.Config {
			if privateDiscoveryAddress(config.Gateway) {
				return config.Gateway, nil
			}
		}
	}
	return "", fmt.Errorf("Swarm manager has no private DNS address; set %s", managerDNSEnv)
}

func privateDiscoveryAddress(host string) bool {
	address, err := netip.ParseAddr(host)
	return err == nil && address.Is4() && address.IsPrivate()
}

func setManagerDNS(spec *swarmtypes.ContainerSpec, address string) {
	if spec == nil || !privateDiscoveryAddress(address) {
		return
	}
	config := swarmtypes.DNSConfig{}
	if spec.DNSConfig != nil {
		config = *spec.DNSConfig
	}
	config.Nameservers = []string{address}
	spec.DNSConfig = &config
	// Overlay uses the same resolver directly for caller-aware discovery.
	spec.Env = setEnv(spec.Env, "DNS", address)
}

func preserveManagerDNS(spec, running *swarmtypes.ContainerSpec) {
	if running != nil && running.DNSConfig != nil && len(running.DNSConfig.Nameservers) == 1 {
		address := running.DNSConfig.Nameservers[0]
		if envValue(running, "DNS") == address {
			setManagerDNS(spec, address)
		}
	}
}

func prepare(ctx context.Context, client *dockerclient.Client, manager, discovery string) error {
	manager = strings.TrimSpace(manager)
	if manager == "" {
		return fmt.Errorf("vector has no Docker manager endpoint")
	}
	image := strings.TrimSpace(os.Getenv("MICROSTACKS_OVERLAY_IMAGE"))
	if image == "" {
		image = defaultOverlayImage
	}
	fmt.Printf("Preparing target node with %s\n", image)
	if err := ensure(ctx, client, image); err != nil {
		return err
	}
	if err := populate(ctx, client, image); err != nil {
		return err
	}
	if err := directories(ctx, client, image); err != nil {
		return err
	}
	return agent(ctx, client, image, manager, discovery)
}

func populate(ctx context.Context, client *dockerclient.Client, image string) error {
	if _, err := client.VolumeInspect(ctx, docker.OVERLAYVOLUME); err != nil {
		if _, err := client.VolumeCreate(ctx, volume.CreateOptions{Name: docker.OVERLAYVOLUME, Driver: "local"}); err != nil {
			return fmt.Errorf("create Overlay volume: %w", err)
		}
	}
	config := &container.Config{
		Image: image, Cmd: strslice.StrSlice{"populate"},
	}
	host := &container.HostConfig{
		AutoRemove: true,
		Mounts:     []mount.Mount{{Type: mount.TypeVolume, Source: docker.OVERLAYVOLUME, Target: docker.OVERLAYDIR}},
	}
	created, err := client.ContainerCreate(ctx, config, host, nil, nil, "")
	if err != nil {
		return fmt.Errorf("create Overlay bootstrap: %w", err)
	}
	if err := client.ContainerStart(ctx, created.ID, container.StartOptions{}); err != nil {
		return fmt.Errorf("start Overlay bootstrap: %w", err)
	}
	status, failures := client.ContainerWait(ctx, created.ID, container.WaitConditionNotRunning)
	select {
	case err := <-failures:
		if err != nil {
			return fmt.Errorf("wait for Overlay bootstrap: %w", err)
		}
	case result := <-status:
		if result.StatusCode != 0 {
			return fmt.Errorf("Overlay bootstrap exited with status %d", result.StatusCode)
		}
	}
	return nil
}

func directories(ctx context.Context, client *dockerclient.Client, image string) error {
	config := &container.Config{
		Image:      image,
		Entrypoint: strslice.StrSlice{"sh", "-c"},
		Cmd:        strslice.StrSlice{"mkdir -p /host/run/microstacks"},
	}
	host := &container.HostConfig{
		AutoRemove: true,
		Mounts:     []mount.Mount{{Type: mount.TypeBind, Source: "/run", Target: "/host/run"}},
	}
	created, err := client.ContainerCreate(ctx, config, host, nil, nil, "")
	if err != nil {
		return fmt.Errorf("create host directory bootstrap: %w", err)
	}
	if err := client.ContainerStart(ctx, created.ID, container.StartOptions{}); err != nil {
		return fmt.Errorf("start host directory bootstrap: %w", err)
	}
	status, failures := client.ContainerWait(ctx, created.ID, container.WaitConditionNotRunning)
	select {
	case err := <-failures:
		if err != nil {
			return fmt.Errorf("wait for host directory bootstrap: %w", err)
		}
	case result := <-status:
		if result.StatusCode != 0 {
			return fmt.Errorf("host directory bootstrap exited with status %d", result.StatusCode)
		}
	}
	return nil
}

func agent(ctx context.Context, client *dockerclient.Client, image, manager, discovery string) error {
	address := ""
	if discovery != "" {
		address = "127.0.6.53"
	}
	if client.DaemonHost() == "unix://"+docker.SOCKET {
		address = "127.0.6.53"
		manager = client.DaemonHost()
	}
	if current, err := client.ContainerInspect(ctx, hostOverlayName); err == nil {
		if current.State != nil && current.State.Running && current.Config != nil && current.Config.Image == image &&
			environment(current.Config.Env, "MICROSTACKS_SWARM_ENDPOINT") == manager &&
			environment(current.Config.Env, dnsBind) == address &&
			environment(current.Config.Env, managerDNSEnv) == discovery {
			return nil
		}
		if current.Config == nil || current.Config.Labels["com.microstacks.managed"] != "true" {
			return fmt.Errorf("container %s is not managed by Microstacks", hostOverlayName)
		}
		if err := client.ContainerRemove(ctx, current.ID, container.RemoveOptions{Force: true}); err != nil {
			return fmt.Errorf("replace Overlay host agent: %w", err)
		}
	} else if !dockerclient.IsErrNotFound(err) {
		return fmt.Errorf("inspect Overlay host agent: %w", err)
	}
	config := &container.Config{
		Image: image,
		Cmd:   strslice.StrSlice{"-D", "--edge", "--interval", "1"},
		Env:   []string{"MICROSTACKS_SWARM_ENDPOINT=" + strings.TrimSpace(manager)},
		Labels: map[string]string{
			"com.microstacks.managed": "true",
		},
	}
	if address != "" {
		config.Env = append(config.Env, dnsBind+"="+address)
	}
	if discovery != "" {
		config.Env = append(config.Env, managerDNSEnv+"="+discovery)
	}
	host := &container.HostConfig{
		Privileged:   true,
		NetworkMode:  "host",
		PidMode:      "host",
		CgroupnsMode: "host",
		RestartPolicy: container.RestartPolicy{
			Name: container.RestartPolicyUnlessStopped,
		},
		Mounts: []mount.Mount{
			{Type: mount.TypeVolume, Source: docker.OVERLAYVOLUME, Target: docker.OVERLAYDIR},
			{Type: mount.TypeBind, Source: "/run/microstacks", Target: "/run/microstacks"},
			{Type: mount.TypeBind, Source: "/sys/fs/bpf", Target: "/sys/fs/bpf"},
			{Type: mount.TypeBind, Source: "/var/run/docker.sock", Target: "/var/run/docker.sock"},
		},
	}
	created, err := client.ContainerCreate(ctx, config, host, nil, nil, hostOverlayName)
	if err != nil {
		return fmt.Errorf("create Overlay host agent: %w", err)
	}
	if err := client.ContainerStart(ctx, created.ID, container.StartOptions{}); err != nil {
		return fmt.Errorf("start Overlay host agent: %w", err)
	}
	return nil
}

func environment(values []string, key string) string {
	prefix := key + "="
	for _, value := range values {
		if strings.HasPrefix(value, prefix) {
			return strings.TrimPrefix(value, prefix)
		}
	}
	return ""
}

func swarm(service swarmtypes.Service) string {
	if service.Spec.TaskTemplate.ContainerSpec == nil {
		return ""
	}
	return envValue(service.Spec.TaskTemplate.ContainerSpec, "MICROSTACKS_SWARM_ENDPOINT")
}
