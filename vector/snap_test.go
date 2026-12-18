// Copyright 2026 Infranet Technologies, PBC
// Author: Ashish Thakwani
// SPDX-License-Identifier: BUSL-1.1
// Change Date: Four years after first public distribution of this version under BUSL-1.1.
// Change License: MPL-2.0 (see LICENSE).

package vector

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"strings"
	"testing"

	"github.com/docker/docker/api/types"
	imagetypes "github.com/docker/docker/api/types/image"
	swarmtypes "github.com/docker/docker/api/types/swarm"
	"github.com/docker/docker/errdefs"
)

func TestManagerDNSIsPreservedWhenProjectingARunningVector(t *testing.T) {
	running := &swarmtypes.ContainerSpec{
		Env:       []string{"DNS=127.0.0.1", "INSTANCE=1"},
		DNSConfig: &swarmtypes.DNSConfig{Nameservers: []string{"127.0.0.1"}, Search: []string{"example.net"}},
	}
	setManagerDNS(running, "10.0.0.4")
	if got := envValue(running, "DNS"); got != "10.0.0.4" {
		t.Fatalf("Overlay resolver = %q", got)
	}
	if len(running.DNSConfig.Nameservers) != 1 || running.DNSConfig.Nameservers[0] != "10.0.0.4" {
		t.Fatalf("Docker resolvers = %v", running.DNSConfig.Nameservers)
	}
	if len(running.DNSConfig.Search) != 1 || running.DNSConfig.Search[0] != "example.net" {
		t.Fatalf("DNS search settings were lost: %v", running.DNSConfig.Search)
	}
	desired := &swarmtypes.ContainerSpec{Env: []string{"DNS=127.0.0.1", "INSTANCE=1"}}
	preserveManagerDNS(desired, running)
	if got := envValue(desired, "DNS"); got != "10.0.0.4" || desired.DNSConfig.Nameservers[0] != got {
		t.Fatalf("projected resolver: Docker=%v Overlay=%q", desired.DNSConfig, got)
	}
}

func TestHostnameDNSUsesOnlyLocalBridgeInVectorSpec(t *testing.T) {
	config := overlayDNS{name: "manager.example.test", bridge: "172.18.0.1", manager: "172.18.0.1"}
	worker := overlayDNS{name: config.name, bridge: "172.20.0.1", bootstrap: "10.0.0.53"}
	spec := &swarmtypes.ContainerSpec{}
	setManagerDNS(spec, worker.resolver())
	if spec.DNSConfig.Nameservers[0] != "172.20.0.1" || envValue(spec, "DNS") != "172.20.0.1" {
		t.Fatalf("worker vector resolver = %#v", spec)
	}
	values := worker.environment()
	if values[dnsNameEnv] != config.name || values[managerDNSEnv] != "" || config.resolver() != "172.18.0.1" {
		t.Fatalf("wrong manager and worker DNS configuration: %#v, %#v", config, worker)
	}
	for _, invalid := range []string{"8.8.8.8", "::1", "single-label", "host:53", "bad-.example.test"} {
		if resolverName(invalid) {
			t.Errorf("accepted invalid manager hostname %q", invalid)
		}
	}
	if !resolverName("Manager.Example.Test.") {
		t.Fatal("rejected a valid manager hostname")
	}
}

func TestEnsurePullsCachedImage(t *testing.T) {
	client := &registry{cached: true, stream: "{\"status\":\"Already exists\",\"id\":\"layer\"}\n"}
	printed := capture(t, func() {
		if err := ensure(context.Background(), client, "caddy:2"); err != nil {
			t.Fatal(err)
		}
	})
	if !strings.Contains(printed, "Ensuring image on target node: caddy:2") {
		t.Fatalf("output = %q", printed)
	}
	if !strings.Contains(printed, "layer: Already exists") {
		t.Fatalf("output = %q", printed)
	}
	if client.pulls != 1 {
		t.Fatalf("pulls = %d, want 1", client.pulls)
	}
}

func TestEnsureDisplaysImagePull(t *testing.T) {
	client := &registry{stream: "{\"status\":\"Pulling from library/caddy\"}\n{\"status\":\"Pull complete\",\"id\":\"layer\"}\n"}
	printed := capture(t, func() {
		if err := ensure(context.Background(), client, "caddy:2"); err != nil {
			t.Fatal(err)
		}
	})
	if !strings.Contains(printed, "Ensuring image on target node: caddy:2") ||
		!strings.Contains(printed, "Pulling from library/caddy") ||
		!strings.Contains(printed, "layer: Pull complete") {
		t.Fatalf("output = %q", printed)
	}
	if client.pulls != 1 {
		t.Fatalf("pulls = %d, want 1", client.pulls)
	}
}

func TestEnsureUsesCachedImageAfterPullFailure(t *testing.T) {
	client := &registry{cached: true, failure: errors.New("registry denied access")}
	printed := capture(t, func() {
		if err := ensure(context.Background(), client, "private:test"); err != nil {
			t.Fatal(err)
		}
	})
	if !strings.Contains(printed, "Using target-local image after pull failed: private:test") {
		t.Fatalf("output = %q", printed)
	}
	if client.pulls != 1 {
		t.Fatalf("pulls = %d, want 1", client.pulls)
	}
}

func TestSettledIgnoresReplacedFailure(t *testing.T) {
	tasks := []swarmtypes.Task{
		{DesiredState: swarmtypes.TaskStateShutdown, Status: swarmtypes.TaskStatus{State: swarmtypes.TaskStateFailed, Err: "old task"}},
		{DesiredState: swarmtypes.TaskStateRunning, Status: swarmtypes.TaskStatus{State: swarmtypes.TaskStatePreparing}},
	}
	if ready, err := settled(tasks); ready || err != nil {
		t.Fatalf("settled() = %v, %v; want false, nil", ready, err)
	}
	tasks[1].Status.State = swarmtypes.TaskStateRunning
	if ready, err := settled(tasks); !ready || err != nil {
		t.Fatalf("settled() = %v, %v; want true, nil", ready, err)
	}
}

func TestSettledIgnoresReplacedRunningTask(t *testing.T) {
	tasks := []swarmtypes.Task{
		{
			DesiredState: swarmtypes.TaskStateShutdown,
			Status:       swarmtypes.TaskStatus{State: swarmtypes.TaskStateRunning},
		},
		{
			DesiredState: swarmtypes.TaskStateRunning,
			Status:       swarmtypes.TaskStatus{State: swarmtypes.TaskStatePreparing},
		},
	}
	ready, err := settled(tasks)
	if err != nil {
		t.Fatal(err)
	}
	if ready {
		t.Fatal("replaced running task reported the vector ready")
	}
}

func TestSettledReportsActiveFailure(t *testing.T) {
	tasks := []swarmtypes.Task{{
		DesiredState: swarmtypes.TaskStateRunning,
		Status:       swarmtypes.TaskStatus{State: swarmtypes.TaskStateRejected, Err: "placement failed"},
	}}
	if ready, err := settled(tasks); ready || err == nil || !strings.Contains(err.Error(), "placement failed") {
		t.Fatalf("settled() = %v, %v; want active task failure", ready, err)
	}
}

func TestPendingSelectsStagedVectors(t *testing.T) {
	staged := uint64(0)
	running := uint64(1)
	vectors := []Instance{
		{Service: swarmtypes.Service{Spec: swarmtypes.ServiceSpec{Mode: swarmtypes.ServiceMode{Replicated: &swarmtypes.ReplicatedService{Replicas: &running}}}}},
		{Service: swarmtypes.Service{Spec: swarmtypes.ServiceSpec{Mode: swarmtypes.ServiceMode{Replicated: &swarmtypes.ReplicatedService{Replicas: &staged}}}}},
	}
	selected := pending(vectors)
	if len(selected) != 1 || selected[0].Service.Spec.Mode.Replicated.Replicas == nil || *selected[0].Service.Spec.Mode.Replicated.Replicas != 0 {
		t.Fatalf("pending() = %#v, want one staged vector", selected)
	}
}

type registry struct {
	cached  bool
	failure error
	pulls   int
	stream  string
}

func (current *registry) ImageInspectWithRaw(context.Context, string) (types.ImageInspect, []byte, error) {
	if current.cached {
		return types.ImageInspect{}, nil, nil
	}
	return types.ImageInspect{}, nil, errdefs.NotFound(errors.New("image not found"))
}

func (current *registry) ImagePull(context.Context, string, imagetypes.PullOptions) (io.ReadCloser, error) {
	current.pulls++
	if current.failure != nil {
		return nil, current.failure
	}
	return io.NopCloser(strings.NewReader(current.stream)), nil
}

func capture(t *testing.T, function func()) string {
	t.Helper()
	read, write, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	original := os.Stdout
	os.Stdout = write
	defer func() { os.Stdout = original }()
	function()
	if err := write.Close(); err != nil {
		t.Fatal(err)
	}
	var output bytes.Buffer
	if _, err := io.Copy(&output, read); err != nil {
		t.Fatal(err)
	}
	if err := read.Close(); err != nil {
		t.Fatal(err)
	}
	return output.String()
}
