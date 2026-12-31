// Copyright 2026 Infranet Technologies, PBC
// Author: Ashish Thakwani
// SPDX-License-Identifier: BUSL-1.1
// Change Date: Four years after first public distribution of this version under BUSL-1.1.
// Change License: MPL-2.0 (see LICENSE).

package vector

import (
	"bytes"
	"context"
	"crypto/md5"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/docker/docker/api/types"
	"github.com/docker/docker/api/types/container"
	imagetypes "github.com/docker/docker/api/types/image"
	"github.com/docker/docker/api/types/mount"
	networktypes "github.com/docker/docker/api/types/network"
	swarmtypes "github.com/docker/docker/api/types/swarm"
	dockerclient "github.com/docker/docker/client"
	"github.com/docker/docker/pkg/jsonmessage"
	"github.com/docker/docker/pkg/stdcopy"
	"github.com/microstacks/stack/block"
	"github.com/microstacks/stack/docker"
	"github.com/moby/term"
)

const (
	MapLabel     = "com.microstacks.vector.map"
	Sequence     = "com.microstacks.vector.map.index"
	ControlLabel = "com.microstacks.vector.control"
	BlockLabel   = "com.microstacks.vector.block"
	IndexLabel   = "com.microstacks.vector.index"
	AddressLabel = "com.microstacks.vector.address"
	DNSLabel     = "com.microstacks.vector.dns"
	StackLabel   = "com.microstacks.vector.stack"
	RuntimeLabel = "com.microstacks.vector.runtime"
	HostLabel    = "com.microstacks.vector.host"
	ingress      = "com.microstacks.edge.local"
)

const deployHostEnv = "MICROSTACKS_DEPLOY_HOST"

type Map struct {
	Name     string
	Control  string
	Index    int
	Address  string
	DNS      string
	Location string
	Runtime  string
	Host     string
	Network  string
	context  context.Context
	client   *dockerclient.Client
	parents  map[string][]string
	route    string
}

type Maps []Map

type Instance struct {
	Vector
	Service swarmtypes.Service
	Map     string
	Control string
	Block   string
	Path    string
	Type    string
	Index   int
	ctx     context.Context
	client  *dockerclient.Client
}

type images interface {
	ImageInspectWithRaw(context.Context, string) (types.ImageInspect, []byte, error)
	ImagePull(context.Context, string, imagetypes.PullOptions) (io.ReadCloser, error)
}

type setting struct {
	index int
}

type Option func(*setting)

type MapOption func(*Map)

// Directory records the Block Stack source used by a Vector Map.
func Directory(location string) MapOption {
	return func(current *Map) {
		current.Location = location
	}
}

func Runtime(protocol string, hosts ...string) MapOption {
	return func(current *Map) {
		current.Runtime = protocol
		if len(hosts) > 0 {
			current.Host = hosts[0]
		}
	}
}

func Slot(index int) Option {
	return func(current *setting) {
		current.index = index
	}
}

func Client(url string) (*dockerclient.Client, error) {
	return docker.Client(url)
}

func List(ctx context.Context, client *dockerclient.Client, controls ...string) (Maps, error) {
	networks, err := client.NetworkList(ctx, networktypes.ListOptions{})
	if err != nil {
		return nil, err
	}
	selected := map[string]bool{}
	for _, control := range controls {
		selected[control] = true
	}
	var maps Maps
	for _, current := range networks {
		name := current.Labels[MapLabel]
		if name == "" {
			continue
		}
		control := current.Labels[ControlLabel]
		if len(selected) > 0 && !selected[control] {
			continue
		}
		index, _ := strconv.Atoi(current.Labels[Sequence])
		maps = append(maps, Map{
			Name: name, Control: control, Index: index, Address: current.Labels[AddressLabel], DNS: current.Labels[DNSLabel], Location: current.Labels[StackLabel],
			Runtime: current.Labels[RuntimeLabel], Host: current.Labels[HostLabel], Network: current.ID, context: ctx, client: client,
		})
	}
	sort.Slice(maps, func(i, j int) bool { return maps[i].Name < maps[j].Name })
	return maps, nil
}

func (maps Maps) Find(name string) (Map, error) {
	for _, current := range maps {
		if current.Name == name {
			return current, nil
		}
	}
	return Map{}, fmt.Errorf("vector map %s not found; deploy it first", name)
}

func RemoveMap(ctx context.Context, client *dockerclient.Client, name string) (Map, error) {
	maps, err := List(ctx, client)
	if err != nil {
		return Map{}, err
	}
	mapping, err := maps.Find(name)
	if err != nil {
		return Map{}, err
	}
	services, err := client.ServiceList(ctx, types.ServiceListOptions{})
	if err != nil {
		return Map{}, err
	}
	for _, service := range services {
		if service.Spec.Labels[MapLabel] != name {
			continue
		}
		if err := client.ServiceRemove(ctx, service.ID); err != nil && !dockerclient.IsErrNotFound(err) {
			return Map{}, fmt.Errorf("remove vector service %s: %w", service.Spec.Name, err)
		}
	}
	deadline := time.Now().Add(30 * time.Second)
	for {
		current, err := client.NetworkList(ctx, networktypes.ListOptions{})
		if err != nil {
			return Map{}, err
		}
		found := false
		for _, network := range current {
			if network.Labels[MapLabel] != name {
				continue
			}
			found = true
			err = client.NetworkRemove(ctx, network.ID)
			if err != nil && !dockerclient.IsErrNotFound(err) && time.Now().After(deadline) {
				return Map{}, fmt.Errorf("remove vector map network: %w", err)
			}
		}
		if !found {
			return mapping, nil
		}
		if time.Now().After(deadline) {
			return Map{}, fmt.Errorf("remove vector map network: timed out")
		}
		time.Sleep(250 * time.Millisecond)
	}
}

func CreateMap(ctx context.Context, client *dockerclient.Client, control, name, address, domain string, options ...MapOption) (Map, error) {
	if address != "" && net.ParseIP(strings.Trim(address, "[]")) == nil {
		return Map{}, fmt.Errorf("invalid mapped IP %s", address)
	}
	maps, err := List(ctx, client)
	if err != nil {
		return Map{}, err
	}
	index := next(control, maps...)
	if name == "" {
		name = identity(control, index)
		if address == "" {
			address = loopback(index)
		}
	}
	for _, current := range maps {
		if current.Name == name {
			return Map{}, fmt.Errorf("vector map %s already exists", name)
		}
	}
	mapping := Map{Name: name, Control: control, Index: index, Address: address, DNS: domain, context: ctx, client: client}
	for _, option := range options {
		option(&mapping)
	}
	labels := map[string]string{MapLabel: name, Sequence: strconv.Itoa(index), ControlLabel: control}
	if mapping.Runtime != "" {
		labels[RuntimeLabel] = mapping.Runtime
	}
	if mapping.Host != "" {
		labels[HostLabel] = mapping.Host
	}
	if address != "" {
		labels[AddressLabel] = address
	}
	if domain != "" {
		labels[DNSLabel] = domain
	}
	if mapping.Location != "" {
		labels[StackLabel] = mapping.Location
	}
	response, err := client.NetworkCreate(ctx, vectorName("map", name, "", 0), networktypes.CreateOptions{
		Driver: "overlay", Scope: "swarm", Attachable: true, Labels: labels,
	})
	if err != nil {
		return Map{}, fmt.Errorf("create vector map %s: %w", name, err)
	}
	mapping.Network = response.ID
	return mapping, nil
}

func identity(control string, index int) string {
	return fmt.Sprintf("%d.%s", index, control)
}

func loopback(index int) string {
	return net.IPv4(127, byte(index>>16), byte(index>>8), byte(index)).String()
}

func next(control string, maps ...Map) int {
	highest := 0
	for _, current := range maps {
		if current.Control != control {
			continue
		}
		if current.Index > highest {
			highest = current.Index
		}
	}
	return highest + 1
}

func envValue(container *swarmtypes.ContainerSpec, key string) string {
	if container == nil {
		return ""
	}
	prefix := key + "="
	for _, current := range container.Env {
		if strings.HasPrefix(current, prefix) {
			return strings.TrimPrefix(current, prefix)
		}
	}
	return ""
}

func sortServices(result []swarmtypes.Service) {
	sort.SliceStable(result, func(i, j int) bool {
		left, _ := strconv.ParseUint(result[i].Spec.Labels[block.RANK], 10, 64)
		right, _ := strconv.ParseUint(result[j].Spec.Labels[block.RANK], 10, 64)
		if left != right {
			return left < right
		}
		return result[i].Spec.Labels[block.PATH] < result[j].Spec.Labels[block.PATH]
	})
}

func (mapping Map) List() ([]Instance, error) {
	return vectors(mapping.context, mapping.client, mapping.Name)
}

// Entries lists vectors and declared dependency records in the map.
func (mapping Map) Entries() ([]Instance, error) {
	return services(mapping.context, mapping.client, mapping.Name)
}

func (mapping Map) Find(address string) (Instance, error) {
	vectors, err := mapping.List()
	if err != nil {
		return Instance{}, err
	}
	if address == mapping.Name {
		for _, current := range vectors {
			if gateway(current.Type) {
				return current, nil
			}
		}
		return Instance{}, fmt.Errorf("router vector %s not found", mapping.Name)
	}
	path, index, err := parse(mapping.Name, address)
	if err != nil {
		return Instance{}, err
	}
	if index == 0 {
		return Instance{}, fmt.Errorf("vector index required for %s", address)
	}
	return FindVector(vectors, path, index)
}

// History returns the retained log history for this vector.
func (current Instance) History() ([]Log, error) {
	return entries(current.ctx, current.client, current.Service.ID)
}

// Flows returns the flow records retained by this vector.
func (current Instance) Flows() ([]byte, error) {
	containerID := current.Snapshot().ID
	if containerID == "" {
		return nil, fmt.Errorf("vector %s is not running", VectorAddress(current.Map, current.Path, current.Type, current.Index))
	}
	execution, err := current.client.ContainerExecCreate(current.ctx, containerID, container.ExecOptions{
		Cmd:          []string{docker.OVERLAY, "flow"},
		User:         "root",
		AttachStdout: true,
		AttachStderr: true,
	})
	if err != nil {
		return nil, err
	}
	stream, err := current.client.ContainerExecAttach(current.ctx, execution.ID, container.ExecAttachOptions{})
	if err != nil {
		return nil, err
	}
	defer stream.Close()
	var stdout bytes.Buffer
	var stderr bytes.Buffer
	if _, err := stdcopy.StdCopy(&stdout, &stderr, stream.Reader); err != nil {
		return nil, err
	}
	result, err := current.client.ContainerExecInspect(current.ctx, execution.ID)
	if err != nil {
		return nil, err
	}
	if result.ExitCode != 0 {
		message := strings.TrimSpace(stderr.String())
		if message == "" {
			message = fmt.Sprintf("flow reader exited with status %d", result.ExitCode)
		}
		return nil, errors.New(message)
	}
	return stdout.Bytes(), nil
}

func vectors(ctx context.Context, client *dockerclient.Client, mapName string) ([]Instance, error) {
	vectors, err := services(ctx, client, mapName)
	if err != nil {
		return nil, err
	}
	var result []Instance
	for _, current := range vectors {
		if linked(current.Service.Spec.Labels) {
			continue
		}
		result = append(result, current)
	}
	return result, nil
}

func services(ctx context.Context, client *dockerclient.Client, mapName string) ([]Instance, error) {
	services, err := client.ServiceList(ctx, types.ServiceListOptions{})
	if err != nil {
		return nil, err
	}
	var result []Instance
	for _, current := range services {
		if current.Spec.Labels[MapLabel] != mapName {
			continue
		}
		index, _ := strconv.Atoi(current.Spec.Labels[IndexLabel])
		state := New()
		if !linked(current.Spec.Labels) {
			state = observe(ctx, client, current)
		}
		result = append(result, Instance{
			Vector:  state,
			Service: current,
			Map:     current.Spec.Labels[MapLabel],
			Control: current.Spec.Labels[ControlLabel],
			Block:   current.Spec.Labels[BlockLabel],
			Path:    normalizePath(current.Spec.Labels[block.PATH]),
			Type:    current.Spec.Labels[block.TYPE],
			Index:   index,
			ctx:     ctx,
			client:  client,
		})
	}
	sort.Slice(result, func(i, j int) bool {
		if result[i].Path != result[j].Path {
			return result[i].Path < result[j].Path
		}
		return result[i].Index < result[j].Index
	})
	return result, nil
}

func (mapping Map) Stage(source swarmtypes.Service, options ...Option) (Instance, error) {
	config := mapping.slot(source, options...)
	spec := mapping.Spec(source, options...)
	response, err := mapping.client.ServiceCreate(mapping.context, spec, types.ServiceCreateOptions{})
	if err != nil {
		return Instance{}, fmt.Errorf("stage %s: %w", VectorAddress(mapping.Name, normalizePath(source.Spec.Labels[block.PATH]), source.Spec.Labels[block.TYPE], config.index), err)
	}
	created, _, err := mapping.client.ServiceInspectWithRaw(mapping.context, response.ID, types.ServiceInspectOptions{})
	if err != nil {
		return Instance{}, err
	}
	return Instance{Vector: observe(mapping.context, mapping.client, created), Service: created, Map: mapping.Name, Control: mapping.Control, Block: source.Spec.Labels[block.BLOCK], Path: normalizePath(source.Spec.Labels[block.PATH]), Type: source.Spec.Labels[block.TYPE], Index: config.index, ctx: mapping.context, client: mapping.client}, nil
}

func (mapping Map) Spec(source swarmtypes.Service, options ...Option) swarmtypes.ServiceSpec {
	config := mapping.slot(source, options...)
	connector := linked(source.Spec.Labels)
	router := gateway(source.Spec.Labels[block.TYPE])
	spec := source.Spec
	name := mapping.name(source, config.index)
	spec.Annotations.Name = name
	spec.Annotations.Labels = copyMap(spec.Annotations.Labels)
	relabel(spec.Annotations.Labels, source.Spec.Name, name)
	for key, value := range source.Spec.Labels {
		if strings.HasPrefix(key, "com.microstacks.") {
			spec.Annotations.Labels[key] = value
		}
	}
	if router {
		spec.Annotations.Labels[block.PATH] = mapping.Name
	}
	spec.Annotations.Labels[MapLabel] = mapping.Name
	spec.Annotations.Labels[Sequence] = strconv.Itoa(mapping.Index)
	spec.Annotations.Labels[ControlLabel] = mapping.Control
	spec.Annotations.Labels[BlockLabel] = source.Spec.Labels[block.BLOCK]
	if connector {
		delete(spec.Annotations.Labels, IndexLabel)
	} else {
		spec.Annotations.Labels[IndexLabel] = strconv.Itoa(config.index)
	}
	if mapping.Address != "" {
		spec.Annotations.Labels[AddressLabel] = mapping.Address
	}
	if mapping.DNS != "" {
		spec.Annotations.Labels[DNSLabel] = mapping.DNS
	}
	if router && mapping.Location != "" {
		spec.Annotations.Labels[StackLabel] = mapping.Location
	}
	if source.Spec.Labels[block.TYPE] == block.COMPONENT && mapping.route != "" {
		spec.Annotations.Labels[mapping.route] = mapping.Network
	}
	if spec.TaskTemplate.ContainerSpec != nil {
		copied := *spec.TaskTemplate.ContainerSpec
		container := &copied
		spec.TaskTemplate.ContainerSpec = container
		container.Labels = copyMap(container.Labels)
		relabel(container.Labels, source.Spec.Name, name)
		for key, value := range spec.Annotations.Labels {
			if strings.HasPrefix(key, "com.microstacks.vector.") {
				container.Labels[key] = value
			}
		}
		if connector {
			container.Env = removeEnv(container.Env, "INSTANCE")
		} else {
			address := VectorAddress(mapping.Name, normalizePath(source.Spec.Labels[block.PATH]), source.Spec.Labels[block.TYPE], config.index)
			container.Env = rewriteEnv(container.Env, mapping, config.index, router)
			container.Env = setEnv(container.Env, MapLabel, mapping.Name)
			container.Env = exportTo(container.Env, mapping.parents[source.Spec.Labels[block.BLOCK]])
			if router && (mapping.DNS != "" || mapping.Address != "") {
				container.Env = exportTo(container.Env, []string{ingress})
			}
			container.Env = setEnv(container.Env, "com.microstacks.path", source.Spec.Labels[block.PATH])
			container.Env = setEnv(container.Env, AddressLabel, address)
			container.Mounts = hostEdgeMounts(container.Mounts, router && windowsEdge(mapping.client))
			if router {
				container.Env = setEnv(container.Env, "com.microstacks.path", mapping.Name)
			}
		}
		if !router && !connector {
			container.DNSConfig = nil
		}
		container.Args = append([]string(nil), container.Args...)
		if router && mapping.route != "" {
			container.Args = argument(container.Args, "--providers.swarm.network=", mapping.Network)
		}
	}
	spec.TaskTemplate.Networks = []swarmtypes.NetworkAttachmentConfig{{Target: mapping.Network, Aliases: []string{"com.microstacks.identity"}}}
	spec.Networks = nil
	spec.TaskTemplate.Resources = nil
	spec.TaskTemplate.Placement = nil
	replicas := uint64(0)
	spec.Mode = swarmtypes.ServiceMode{Replicated: &swarmtypes.ReplicatedService{Replicas: &replicas}}
	return spec
}

const runtimeDirectory = "/run/microstacks"

func windowsEdge(client *dockerclient.Client) bool {
	if client == nil || client.DaemonHost() != "unix://"+docker.SOCKET {
		return false
	}
	// The Windows Sandbox creates this marker before starting Docker.
	_, err := os.Stat(runtimeDirectory + "/windows-edge")
	return err == nil
}

func hostEdgeMounts(mounts []mount.Mount, windowsRouter bool) []mount.Mount {
	const target = "/run/microstacks-host"
	managed := func(item mount.Mount) bool {
		return item.Type == mount.TypeBind && item.Source == runtimeDirectory && item.Target == target && item.ReadOnly
	}
	if hasMount := slices.ContainsFunc(mounts, managed); hasMount {
		if windowsRouter {
			return mounts
		}
		return slices.DeleteFunc(slices.Clone(mounts), managed)
	}
	if !windowsRouter {
		return mounts
	}
	return append(slices.Clone(mounts), mount.Mount{
		Type: mount.TypeBind, Source: runtimeDirectory, Target: target, ReadOnly: true,
	})
}

func (mapping Map) name(source swarmtypes.Service, index int) string {
	return vectorName(mapping.Name, source.Spec.Labels[block.BLOCK], source.Spec.Labels[block.PATH], index)
}

func (mapping Map) slot(source swarmtypes.Service, options ...Option) setting {
	config := settings(options)
	if linked(source.Spec.Labels) {
		config.index = 0
	} else if gateway(source.Spec.Labels[block.TYPE]) && mapping.Index > 0 {
		config.index = mapping.Index
	}
	return config
}

func settings(options []Option) setting {
	current := setting{index: 1}
	for _, option := range options {
		option(&current)
	}
	return current
}

func argument(arguments []string, prefix string, value string) []string {
	option := prefix + value
	for index, argument := range arguments {
		if strings.HasPrefix(argument, prefix) {
			arguments[index] = option
			return arguments
		}
	}
	return append(arguments, option)
}

func SourceFor(v Instance, sources []swarmtypes.Service) (swarmtypes.Service, error) {
	for _, source := range sources {
		if source.Spec.Labels[block.BLOCK] == v.Block {
			return source, nil
		}
	}
	return swarmtypes.Service{}, fmt.Errorf("block %s for vector %s is unavailable", v.Block, VectorAddress(v.Map, v.Path, v.Type, v.Index))
}

func NextIndex(vectors []Instance, blockHash string) int {
	next := 1
	for _, current := range vectors {
		if current.Block == blockHash && current.Index >= next {
			next = current.Index + 1
		}
	}
	return next
}

func VectorAddress(mapName, path, kind string, index int) string {
	if gateway(kind) {
		return mapName
	}
	path = normalizePath(path)
	if path == "/" {
		return fmt.Sprintf("%s/%d", mapName, index)
	}
	return fmt.Sprintf("%s%s/%d", mapName, path, index)
}

func gateway(kind string) bool {
	return kind == block.GATEWAY || kind == block.ROUTER
}

func ParseTarget(ctx context.Context, client *dockerclient.Client, address string) (Map, string, int, error) {
	maps, err := List(ctx, client)
	if err != nil {
		return Map{}, "", 0, err
	}
	sort.Slice(maps, func(i, j int) bool { return len(maps[i].Name) > len(maps[j].Name) })
	for _, current := range maps {
		if address == current.Name {
			return current, "", 1, nil
		}
		prefix := current.Name + "/"
		if !strings.HasPrefix(address, prefix) {
			continue
		}
		path, index, err := parse(current.Name, address)
		return current, path, index, err
	}
	return Map{}, "", 0, fmt.Errorf("vector map for %s not found", address)
}

func parse(name, address string) (string, int, error) {
	prefix := name + "/"
	if !strings.HasPrefix(address, prefix) {
		return "", 0, fmt.Errorf("vector %s does not belong to map %s", address, name)
	}
	rest := strings.TrimPrefix(address, prefix)
	parts := strings.Split(strings.Trim(rest, "/"), "/")
	if len(parts) == 1 && parts[0] == "" {
		return "/", 0, nil
	}
	index, err := strconv.Atoi(parts[len(parts)-1])
	if err != nil {
		return normalizePath("/" + strings.Join(parts, "/")), 0, nil
	}
	return normalizePath("/" + strings.Join(parts[:len(parts)-1], "/")), index, nil
}

func FindVector(vectors []Instance, path string, index int) (Instance, error) {
	for _, current := range vectors {
		if current.Path == normalizePath(path) && current.Index == index {
			return current, nil
		}
	}
	return Instance{}, fmt.Errorf("vector %s/%d not found", strings.TrimPrefix(normalizePath(path), "/"), index)
}

func Pull(ctx context.Context, client images, image string) error {
	reader, err := client.ImagePull(ctx, image, imagetypes.PullOptions{})
	if err != nil {
		return err
	}
	defer reader.Close()
	terminal, attached := term.GetFdInfo(os.Stdout)
	return jsonmessage.DisplayJSONMessagesStream(reader, os.Stdout, terminal, attached, nil)
}

func vectorName(mapName, hash, path string, index int) string {
	sum := md5.Sum([]byte(mapName + "|" + hash + "|" + path + "|" + strconv.Itoa(index)))
	return "vector-" + hex.EncodeToString(sum[:])
}

func linked(labels map[string]string) bool {
	return labels[block.LINK] != "" || block.Target(labels) != ""
}

func rewriteEnv(envs []string, current Map, index int, gateway bool) []string {
	result := append([]string(nil), envs...)
	result = setEnv(result, "INSTANCE", strconv.Itoa(index))
	result = setEnv(result, deployHostEnv, deploymentHost(current))
	if gateway {
		domain := current.Name
		if current.DNS != "" {
			domain = current.DNS
		}
		result = setEnv(result, "DOMAIN", domain)
		result = setEnv(result, "com.microstacks.path", current.Name)
	}
	// Older named deployments stored the wildcard as an allocation sentinel.
	if address := net.ParseIP(strings.Trim(current.Address, "[]")); address != nil &&
		(!address.IsUnspecified() || (address.Equal(net.IPv4zero) && current.DNS == "")) {
		result = setEnv(result, "com.microstacks.edge.address", address.String())
	}
	if !gateway {
		result = setEnv(result, "DNS", loopback(1))
	}
	return result
}

func deploymentHost(current Map) string {
	if current.DNS != "" {
		return current.DNS
	}
	if ip := net.ParseIP(strings.Trim(current.Address, "[]")); ip != nil && !ip.IsUnspecified() {
		if ip.To4() == nil {
			return "[" + ip.String() + "]"
		}
		return ip.String()
	}
	return current.Name
}

func setEnv(envs []string, key, value string) []string {
	prefix := key + "="
	result := make([]string, 0, len(envs)+1)
	for _, current := range envs {
		if !strings.HasPrefix(current, prefix) {
			result = append(result, current)
		}
	}
	return append(result, prefix+value)
}

func removeEnv(envs []string, key string) []string {
	prefix := key + "="
	result := make([]string, 0, len(envs))
	for _, current := range envs {
		if !strings.HasPrefix(current, prefix) {
			result = append(result, current)
		}
	}
	return result
}

func exportTo(envs []string, parents []string) []string {
	result := append([]string(nil), envs...)
	for index, current := range result {
		key, value, found := strings.Cut(current, "=")
		if !found || !strings.HasPrefix(key, block.ENDPOINT+".") {
			continue
		}
		suffix := exportPort(value)
		for _, parent := range parents {
			if parent == "" || exportsTo(value, parent) {
				continue
			}
			if value != "" {
				value += ","
			}
			value += parent + suffix
		}
		result[index] = key + "=" + value
	}
	return result
}

func exportPort(value string) string {
	target := strings.TrimSpace(strings.Split(value, ",")[0])
	if _, remote, found := strings.Cut(target, "@"); found {
		target = remote
	}
	if _, port, found := strings.Cut(target, ":"); found {
		return ":" + port
	}
	return ""
}

func exportsTo(value string, parent string) bool {
	for _, target := range strings.Split(value, ",") {
		target = strings.TrimSpace(target)
		if _, remote, found := strings.Cut(target, "@"); found {
			target = remote
		}
		host, _, _ := strings.Cut(target, ":")
		if host == parent {
			return true
		}
	}
	return false
}

func relabel(labels map[string]string, oldName, newName string) {
	updates := map[string]string{}
	for key, value := range labels {
		newKey := strings.ReplaceAll(key, oldName, newName)
		newValue := strings.ReplaceAll(value, oldName, newName)
		if newKey != key {
			delete(labels, key)
		}
		updates[newKey] = newValue
	}
	for key, value := range updates {
		labels[key] = value
	}
}

func copyMap(source map[string]string) map[string]string {
	result := map[string]string{}
	for key, value := range source {
		result[key] = value
	}
	return result
}

func normalizePath(value string) string {
	value = strings.TrimSpace(value)
	if value == "" || value == "/" {
		return "/"
	}
	return "/" + strings.Trim(value, "/")
}
