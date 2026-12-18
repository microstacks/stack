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
	"regexp"
	"slices"
	"strings"
	"time"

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
	defaultOverlayImage = "microstacks/overlay@sha256:5672bd1d45dbe1bff06c848483c555f9923952fdc691e6e566f2abdbaef943bd"
	hostOverlayName     = "microstacks-host-overlay"
	dnsBind             = "MICROSTACKS_DNS_BIND_ADDRESS"
	managerDNSEnv       = "MICROSTACKS_MANAGER_DNS"
	dnsNameEnv          = "MICROSTACKS_MANAGER_DNS_NAME"
	dnsBridgeEnv        = "MICROSTACKS_DNS_BRIDGE"
	dnsBootstrapEnv     = "MICROSTACKS_MANAGER_DNS_BOOTSTRAP"
	dnsNameCapability   = "com.microstacks.overlay.manager-dns-name"
)

type overlayDNS struct {
	manager, name, bridge, bootstrap string
}

var dnsLabel = regexp.MustCompile(`^[a-zA-Z0-9]([a-zA-Z0-9-]{0,61}[a-zA-Z0-9])?$`)

func resolverName(value string) bool {
	name := strings.TrimSuffix(value, ".")
	if _, err := netip.ParseAddr(name); err == nil {
		return false
	}
	if len(name) > 253 || !strings.Contains(name, ".") {
		return false
	}
	for _, part := range strings.Split(name, ".") {
		if !dnsLabel.MatchString(part) {
			return false
		}
	}
	return true
}

// Prepare starts the runtime support on a native manager.
func (current Placement) Prepare() error {
	client := current.Manager
	if client.DaemonHost() != dockerclient.DefaultDockerHost || !strings.HasPrefix(client.DaemonHost(), "unix://") {
		return fmt.Errorf("native setup requires the local Docker socket")
	}
	if _, err := local(current.Context, client); err != nil {
		return err
	}
	discovery, err := managerDNS(current.Context, client)
	if err != nil {
		return err
	}
	return prepare(current.Context, client, client.DaemonHost(), discovery)
}

func managerDNS(ctx context.Context, client *dockerclient.Client) (overlayDNS, error) {
	var config overlayDNS
	value := strings.TrimSpace(os.Getenv(managerDNSEnv))
	config.bootstrap = strings.TrimSpace(os.Getenv(dnsBootstrapEnv))
	if value == "" {
		// Subsequent snap commands must not replace a working hostname forwarder
		// with the IP-based defaults just because the shell lost its environment.
		current, err := client.ContainerInspect(ctx, hostOverlayName)
		if err != nil && !dockerclient.IsErrNotFound(err) {
			return config, fmt.Errorf("inspect Overlay DNS settings: %w", err)
		}
		if err == nil && current.Config != nil && current.Config.Labels["com.microstacks.managed"] == "true" {
			value = environment(current.Config.Env, dnsNameEnv)
			if config.bootstrap == "" {
				config.bootstrap = environment(current.Config.Env, dnsBootstrapEnv)
			}
		}
	}
	if value != "" {
		switch {
		case privateDiscoveryAddress(value):
			return overlayDNS{manager: value}, nil
		case !resolverName(value):
			return config, fmt.Errorf("%s must be a private IPv4 address or a DNS hostname", managerDNSEnv)
		}
		config.name = strings.ToLower(strings.TrimSuffix(value, "."))
		if config.bootstrap != "" {
			addr, err := netip.ParseAddr(config.bootstrap)
			if err != nil || addr.IsUnspecified() || addr.IsMulticast() {
				return config, fmt.Errorf("%s must be a resolver IP address", dnsBootstrapEnv)
			}
		}
	}
	var err error
	if config.name != "" {
		config.bridge, err = discoveryBridge(ctx, client)
		config.manager = config.bridge
	} else {
		config.manager, err = managerDiscovery(ctx, client)
	}
	return config, err
}

func managerDiscovery(ctx context.Context, client *dockerclient.Client) (string, error) {
	info, err := client.Info(ctx)
	if err != nil {
		return "", fmt.Errorf("inspect Swarm manager for DNS discovery: %w", err)
	}
	if address := strings.TrimSpace(info.Swarm.NodeAddr); privateDiscoveryAddress(address) {
		return address, nil
	}
	// A single-node installation advertises loopback. Vectors need the
	// bridge gateway as a reachable DNS destination instead.
	if info.Swarm.Nodes == 1 {
		return discoveryBridge(ctx, client)
	}
	return "", fmt.Errorf("Swarm manager has no private DNS address; set %s to its private IP", managerDNSEnv)
}

func discoveryBridge(ctx context.Context, client *dockerclient.Client) (string, error) {
	// Docker can finish Swarm initialization before creating its gateway bridge.
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	retry := time.NewTicker(250 * time.Millisecond)
	defer retry.Stop()
	for {
		bridge, err := client.NetworkInspect(ctx, "docker_gwbridge", types.NetworkInspectOptions{})
		if err == nil {
			for _, config := range bridge.IPAM.Config {
				if privateDiscoveryAddress(config.Gateway) {
					return config.Gateway, nil
				}
			}
			return "", fmt.Errorf("Swarm bridge has no private IPv4 gateway for DNS discovery")
		}
		if !dockerclient.IsErrNotFound(err) {
			return "", fmt.Errorf("inspect Swarm bridge for DNS discovery: %w", err)
		}
		select {
		case <-ctx.Done():
			return "", fmt.Errorf("waiting for Docker to create docker_gwbridge for DNS discovery: %w", ctx.Err())
		case <-retry.C:
		}
	}
}

func (config overlayDNS) resolver() string {
	if config.bridge != "" {
		return config.bridge
	}
	return config.manager
}

func (config overlayDNS) worker(ctx context.Context, client *dockerclient.Client) (overlayDNS, error) {
	if config.name == "" {
		return overlayDNS{}, nil
	}
	bridge, err := discoveryBridge(ctx, client)
	return overlayDNS{name: config.name, bridge: bridge, bootstrap: config.bootstrap}, err
}

func (config overlayDNS) environment() map[string]string {
	return map[string]string{
		managerDNSEnv:   config.manager,
		dnsNameEnv:      config.name,
		dnsBridgeEnv:    config.bridge,
		dnsBootstrapEnv: config.bootstrap,
	}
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

func prepare(ctx context.Context, client *dockerclient.Client, manager string, discovery overlayDNS) error {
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
	if discovery.name != "" {
		metadata, _, err := client.ImageInspectWithRaw(ctx, image)
		if err != nil {
			return fmt.Errorf("inspect Overlay hostname DNS support: %w", err)
		}
		if metadata.Config == nil || metadata.Config.Labels[dnsNameCapability] != "true" {
			return fmt.Errorf("Overlay image %s does not support manager DNS hostnames; select a compatible MICROSTACKS_OVERLAY_IMAGE", image)
		}
	}
	if err := populate(ctx, client, image); err != nil {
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

func agent(ctx context.Context, client *dockerclient.Client, image, manager string, discovery overlayDNS) error {
	address := ""
	if client.DaemonHost() == "unix://"+docker.SOCKET {
		address = "127.0.6.53"
		manager = client.DaemonHost()
	}
	if current, err := client.ContainerInspect(ctx, hostOverlayName); err == nil {
		if current.State != nil && current.State.Running && current.Config != nil && current.Config.Image == image &&
			environment(current.Config.Env, "MICROSTACKS_SWARM_ENDPOINT") == manager &&
			environment(current.Config.Env, dnsBind) == address &&
			discovery.matches(current.Config.Env) &&
			!slices.ContainsFunc(current.Mounts, func(item types.MountPoint) bool {
				return item.Type == mount.TypeBind && item.Destination == runtimeDirectory
			}) {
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
	for key, value := range discovery.environment() {
		if value != "" {
			config.Env = append(config.Env, key+"="+value)
		}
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

func (config overlayDNS) matches(env []string) bool {
	for key, value := range config.environment() {
		if environment(env, key) != value {
			return false
		}
	}
	return true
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
