// Copyright 2026 Infranet Technologies, PBC
// Author: Ashish Thakwani
// SPDX-License-Identifier: BUSL-1.1
// Change Date: Four years after first public distribution of this version under BUSL-1.1.
// Change License: MPL-2.0 (see LICENSE).

package vector

import (
	"testing"

	"github.com/docker/docker/api/types/mount"
	swarmtypes "github.com/docker/docker/api/types/swarm"
	"github.com/microstacks/stack/block"
)

func TestMapsFind(t *testing.T) {
	maps := Maps{
		{Name: "wordpress.com", Control: "wordpress"},
		{Name: "na.wordpress.com", Control: "wordpress"},
	}

	mapping, err := maps.Find("na.wordpress.com")
	if err != nil {
		t.Fatal(err)
	}
	if mapping.Control != "wordpress" {
		t.Fatalf("control = %q, want wordpress", mapping.Control)
	}
	if _, err := maps.Find("mysql.com"); err == nil {
		t.Fatal("Find() accepted a map outside the Block Stack")
	}
}

func TestVectorSpecStagesIndependentService(t *testing.T) {
	replicas := uint64(7)
	source := swarmtypes.Service{Spec: swarmtypes.ServiceSpec{
		Annotations: swarmtypes.Annotations{
			Name: "control-service",
			Labels: map[string]string{
				block.BLOCK: "block-hash",
				block.PATH:  "/mysql",
				block.TYPE:  block.SERVICE,
			},
		},
		TaskTemplate: swarmtypes.TaskSpec{
			ContainerSpec: &swarmtypes.ContainerSpec{
				Image: "mysql:latest",
				Env:   []string{"INSTANCE={{.Task.Slot}}", "DNS=10.0.0.2"},
			},
			Networks:  []swarmtypes.NetworkAttachmentConfig{{Target: "control-network", Aliases: []string{"com.microstacks.identity"}}},
			Resources: &swarmtypes.ResourceRequirements{},
			Placement: &swarmtypes.Placement{Constraints: []string{"node.id==old"}},
		},
		Mode: swarmtypes.ServiceMode{Replicated: &swarmtypes.ReplicatedService{Replicas: &replicas}},
	}}

	mapping := Map{Name: "example.com", Control: "example.com", Network: "map-network"}
	spec := mapping.Spec(source, Slot(2))
	if spec.Labels[block.BLOCK] != "block-hash" || spec.Labels[BlockLabel] != "block-hash" {
		t.Fatalf("labels = %#v", spec.Labels)
	}
	if spec.Labels[block.PATH] != "/mysql" {
		t.Fatalf("block path = %q", spec.Labels[block.PATH])
	}
	if spec.Labels[IndexLabel] != "2" || spec.Labels[MapLabel] != "example.com" {
		t.Fatalf("vector identity labels = %#v", spec.Labels)
	}
	if spec.TaskTemplate.ContainerSpec.Labels[BlockLabel] != "block-hash" ||
		spec.TaskTemplate.ContainerSpec.Labels[MapLabel] != "example.com" ||
		spec.TaskTemplate.ContainerSpec.Labels[IndexLabel] != "2" {
		t.Fatalf("container vector identity labels = %#v", spec.TaskTemplate.ContainerSpec.Labels)
	}
	if spec.TaskTemplate.Networks[0].Target != "map-network" {
		t.Fatalf("network = %q", spec.TaskTemplate.Networks[0].Target)
	}
	if len(spec.TaskTemplate.Networks) != 1 {
		t.Fatalf("networks = %#v", spec.TaskTemplate.Networks)
	}
	if spec.TaskTemplate.Resources != nil || spec.TaskTemplate.Placement != nil {
		t.Fatalf("staged vector retained scheduler state: %#v", spec.TaskTemplate)
	}
	if spec.Mode.Replicated == nil || spec.Mode.Replicated.Replicas == nil || *spec.Mode.Replicated.Replicas != 0 {
		t.Fatalf("replicas = %#v", spec.Mode)
	}
	if got := envValue(spec.TaskTemplate.ContainerSpec, "INSTANCE"); got != "2" {
		t.Fatalf("INSTANCE = %q", got)
	}
	if got := envValue(spec.TaskTemplate.ContainerSpec, "com.microstacks.path"); got != "/mysql" {
		t.Fatalf("com.microstacks.path = %q", got)
	}
	if got := envValue(spec.TaskTemplate.ContainerSpec, AddressLabel); got != "example.com/mysql/2" {
		t.Fatalf("%s = %q", AddressLabel, got)
	}
	mounts := spec.TaskTemplate.ContainerSpec.Mounts
	if len(mounts) != 0 {
		t.Fatalf("native vector should not mount host runtime state: %#v", mounts)
	}
	if got := envValue(spec.TaskTemplate.ContainerSpec, "DNS"); got != "127.0.0.1" {
		t.Fatalf("DNS = %q", got)
	}
	if got := envValue(spec.TaskTemplate.ContainerSpec, MapLabel); got != "example.com" {
		t.Fatalf("%s = %q", MapLabel, got)
	}
	if spec.TaskTemplate.ContainerSpec.DNSConfig != nil {
		t.Fatalf("DNSConfig = %#v, want nil", spec.TaskTemplate.ContainerSpec.DNSConfig)
	}

	source.Spec.TaskTemplate.ContainerSpec.Env = append(source.Spec.TaskTemplate.ContainerSpec.Env,
		"MICROSTACKS_SWARM_ENDPOINT=unix:///var/run/docker.sock")
	native := mapping.Spec(source, Slot(2)).TaskTemplate.ContainerSpec
	if got := envValue(native, "DNS"); got != "127.0.0.1" {
		t.Fatalf("native DNS = %q, want local Overlay", got)
	}
	for _, container := range []*swarmtypes.ContainerSpec{spec.TaskTemplate.ContainerSpec, native} {
		if got := envValue(container, "MICROSTACKS_ROUTER_DNS"); got != "" {
			t.Fatalf("workload still uses router DNS: %q", got)
		}
	}
}

func TestHostEdgeMounts(t *testing.T) {
	data := mount.Mount{Type: mount.TypeVolume, Source: "data", Target: "/data"}
	withEdge := hostEdgeMounts([]mount.Mount{data}, true)
	if len(withEdge) != 2 || withEdge[1].Type != mount.TypeBind || withEdge[1].Source != "/run/microstacks" ||
		withEdge[1].Target != "/run/microstacks-host" || !withEdge[1].ReadOnly {
		t.Fatalf("Windows router mounts = %#v", withEdge)
	}
	if got := hostEdgeMounts(withEdge, true); len(got) != 2 {
		t.Fatalf("duplicated Windows edge mount: %#v", got)
	}
	if got := hostEdgeMounts(withEdge, false); len(got) != 1 || got[0].Source != data.Source {
		t.Fatalf("expected only the app data mount, got %#v", got)
	}
	if withEdge[1].Target != "/run/microstacks-host" {
		t.Fatal("removing the mount modified the source spec")
	}
}

func TestVectorSpecUsesMappedDNSNameForRouter(t *testing.T) {
	source := swarmtypes.Service{Spec: swarmtypes.ServiceSpec{
		Annotations: swarmtypes.Annotations{Labels: map[string]string{
			block.BLOCK: "router-hash",
			block.PATH:  "control.example",
			block.TYPE:  block.GATEWAY,
		}},
		TaskTemplate: swarmtypes.TaskSpec{ContainerSpec: &swarmtypes.ContainerSpec{Env: []string{
			"com.microstacks.block.endpoint.tcp.80=",
		}}},
	}}

	mapping := Map{Name: "example.com", Control: "example.com", DNS: "site.example", Network: "map-network"}
	spec := mapping.Spec(source, Slot(1))
	if got := envValue(spec.TaskTemplate.ContainerSpec, "DOMAIN"); got != "site.example" {
		t.Fatalf("DOMAIN = %q, want site.example", got)
	}
	if got := envValue(spec.TaskTemplate.ContainerSpec, "com.microstacks.path"); got != "example.com" {
		t.Fatalf("com.microstacks.path = %q, want example.com", got)
	}
	if got := spec.Labels[block.PATH]; got != "example.com" {
		t.Fatalf("router path label = %q, want example.com", got)
	}
}

func TestDeployHostEnvironment(t *testing.T) {
	for _, tc := range []struct {
		name    string
		address string
		dns     string
		want    string
	}{
		{name: "chosen.local", dns: "chosen.local", want: "chosen.local"},
		{name: "default.local", address: "127.42.0.3", want: "127.42.0.3"},
		{name: "default.local", address: "::1", want: "[::1]"},
		{name: "default.local", address: "0.0.0.0", want: "default.local"},
		{name: "default.local", dns: "chosen.local", address: "0.0.0.0", want: "chosen.local"},
	} {
		for _, router := range []bool{false, true} {
			spec := &swarmtypes.ContainerSpec{Env: rewriteEnv(
				[]string{"MICROSTACKS_DEPLOY_HOST=wrong.local"},
				Map{Name: tc.name, Address: tc.address, DNS: tc.dns}, 1, router,
			)}
			if got := envValue(spec, deployHostEnv); got != tc.want {
				t.Errorf("deploy host for %q (%s), router=%v: got %q, want %q", tc.name, tc.address, router, got, tc.want)
			}
		}
	}
}

func TestVectorSpecExposesDeployedRouterToEdge(t *testing.T) {
	source := swarmtypes.Service{Spec: swarmtypes.ServiceSpec{
		Annotations: swarmtypes.Annotations{Labels: map[string]string{
			block.BLOCK: "router-hash",
			block.PATH:  "control.example",
			block.TYPE:  block.GATEWAY,
		}},
		TaskTemplate: swarmtypes.TaskSpec{ContainerSpec: &swarmtypes.ContainerSpec{Env: []string{
			block.ENDPOINT + ".tcp.80=",
		}}},
	}}

	mapping := Map{Name: "1.example", Control: "example", DNS: "example", Address: "0.0.0.0", Network: "map-network"}
	spec := mapping.Spec(source, Slot(1))
	if got := envValue(spec.TaskTemplate.ContainerSpec, block.ENDPOINT+".tcp.80"); got != ingress {
		t.Fatalf("router endpoint = %q, want %s", got, ingress)
	}
	if got := envValue(spec.TaskTemplate.ContainerSpec, "com.microstacks.edge.address"); got != "" {
		t.Fatalf("edge address = %q, want edge allocation", got)
	}
	if replicas := spec.Mode.Replicated.Replicas; replicas == nil || *replicas != 0 {
		t.Fatalf("staged replicas = %v, want 0", replicas)
	}
}

func TestVectorSpecUsesRequestedEdgeAddress(t *testing.T) {
	source := swarmtypes.Service{Spec: swarmtypes.ServiceSpec{
		Annotations: swarmtypes.Annotations{Labels: map[string]string{
			block.BLOCK: "router-hash",
			block.PATH:  "control.example",
			block.TYPE:  block.GATEWAY,
		}},
		TaskTemplate: swarmtypes.TaskSpec{ContainerSpec: &swarmtypes.ContainerSpec{Env: []string{
			block.ENDPOINT + ".tcp.80=",
		}}},
	}}

	mapping := Map{Name: "1.example", Control: "example", DNS: "example", Address: "127.2.3.4", Network: "map-network"}
	spec := mapping.Spec(source, Slot(1))
	if got := envValue(spec.TaskTemplate.ContainerSpec, "com.microstacks.edge.address"); got != "127.2.3.4" {
		t.Fatalf("edge address = %q, want 127.2.3.4", got)
	}
	if got := envValue(spec.TaskTemplate.ContainerSpec, block.ENDPOINT+".tcp.80"); got != ingress {
		t.Fatalf("router endpoint = %q, want %s", got, ingress)
	}
}

func TestVectorSpecExposesRequestedAddressWithoutDNSName(t *testing.T) {
	source := swarmtypes.Service{Spec: swarmtypes.ServiceSpec{
		Annotations: swarmtypes.Annotations{Labels: map[string]string{
			block.BLOCK: "router-hash",
			block.PATH:  "control.example",
			block.TYPE:  block.GATEWAY,
		}},
		TaskTemplate: swarmtypes.TaskSpec{ContainerSpec: &swarmtypes.ContainerSpec{Env: []string{
			block.ENDPOINT + ".tcp.80=",
		}}},
	}}

	for _, address := range []string{"127.2.3.4", "0.0.0.0"} {
		mapping := Map{Name: "1.example", Control: "example", Address: address, Network: "map-network"}
		spec := mapping.Spec(source, Slot(1))
		if got := envValue(spec.TaskTemplate.ContainerSpec, block.ENDPOINT+".tcp.80"); got != ingress {
			t.Fatalf("router endpoint = %q, want %s", got, ingress)
		}
		if got := envValue(spec.TaskTemplate.ContainerSpec, "com.microstacks.edge.address"); got != address {
			t.Fatalf("edge address = %q, want %q", got, address)
		}
	}
}

func TestVectorSpecKeepsDependencyRouterPrivate(t *testing.T) {
	source := swarmtypes.Service{Spec: swarmtypes.ServiceSpec{
		Annotations: swarmtypes.Annotations{Labels: map[string]string{
			block.BLOCK: "router-hash",
			block.PATH:  "dependency",
			block.TYPE:  block.GATEWAY,
		}},
		TaskTemplate: swarmtypes.TaskSpec{ContainerSpec: &swarmtypes.ContainerSpec{Env: []string{
			block.ENDPOINT + ".tcp.3306=",
		}}},
	}}

	mapping := Map{Name: "1.dependency", Control: "dependency", Network: "map-network"}
	spec := mapping.Spec(source, Slot(1))
	if got := envValue(spec.TaskTemplate.ContainerSpec, block.ENDPOINT+".tcp.3306"); got != "" {
		t.Fatalf("private router endpoint = %q, want no edge export", got)
	}
}

func TestVectorSpecRecordsFilesystemStackOnRouter(t *testing.T) {
	source := swarmtypes.Service{Spec: swarmtypes.ServiceSpec{
		Annotations: swarmtypes.Annotations{Labels: map[string]string{
			block.BLOCK: "router-hash",
			block.PATH:  "control.example",
			block.TYPE:  block.GATEWAY,
		}},
		TaskTemplate: swarmtypes.TaskSpec{ContainerSpec: &swarmtypes.ContainerSpec{}},
	}}

	mapping := Map{Name: "example.com", Control: "example.com", Location: "/stacks/example", Network: "map-network"}
	spec := mapping.Spec(source, Slot(1))
	if got := spec.Labels[StackLabel]; got != "/stacks/example" {
		t.Fatalf("stack label = %q", got)
	}
	if got := spec.TaskTemplate.ContainerSpec.Labels[StackLabel]; got != "/stacks/example" {
		t.Fatalf("container stack label = %q", got)
	}
}

func TestVectorSpecUsesMapIndexForRouterInstance(t *testing.T) {
	source := swarmtypes.Service{Spec: swarmtypes.ServiceSpec{
		Annotations: swarmtypes.Annotations{Labels: map[string]string{
			block.BLOCK: "router-hash",
			block.PATH:  "mysql",
			block.TYPE:  block.GATEWAY,
		}},
		TaskTemplate: swarmtypes.TaskSpec{ContainerSpec: &swarmtypes.ContainerSpec{}},
	}}

	mapping := Map{Name: "second.mysql", Control: "mysql", Index: 2, Network: "map-network"}
	spec := mapping.Spec(source, Slot(1))
	if got := spec.Labels[IndexLabel]; got != "2" {
		t.Fatalf("router vector index = %q, want 2", got)
	}
	if got := spec.Labels[Sequence]; got != "2" {
		t.Fatalf("map index = %q, want 2", got)
	}
	if got := envValue(spec.TaskTemplate.ContainerSpec, "INSTANCE"); got != "2" {
		t.Fatalf("INSTANCE = %q, want 2", got)
	}
}

func TestVectorSpecKeepsBlockIndexForNonRouter(t *testing.T) {
	source := swarmtypes.Service{Spec: swarmtypes.ServiceSpec{
		Annotations: swarmtypes.Annotations{Labels: map[string]string{
			block.BLOCK: "mysql-hash",
			block.PATH:  "/mysql",
			block.TYPE:  block.SERVICE,
		}},
		TaskTemplate: swarmtypes.TaskSpec{ContainerSpec: &swarmtypes.ContainerSpec{}},
	}}

	mapping := Map{Name: "second.example", Control: "example", Index: 2, Network: "map-network"}
	spec := mapping.Spec(source, Slot(3))
	if got := envValue(spec.TaskTemplate.ContainerSpec, "INSTANCE"); got != "3" {
		t.Fatalf("INSTANCE = %q, want 3", got)
	}
}

func TestNextMapIndexUsesHighestIndex(t *testing.T) {
	maps := []Map{
		{Name: "first.mysql", Control: "mysql", Index: 1},
		{Name: "second.mysql", Control: "mysql", Index: 2},
		{Name: "wordpress", Control: "wordpress", Index: 1},
	}
	if got := next("mysql", maps...); got != 3 {
		t.Fatalf("next = %d, want 3", got)
	}
}

func TestMapIdentityUsesInstance(t *testing.T) {
	if got := identity("wordpress.com", 2); got != "2.wordpress.com" {
		t.Fatalf("identity = %q, want 2.wordpress.com", got)
	}
}

func TestDependencyLoopbackUsesInstance(t *testing.T) {
	if got := loopback(1); got != "127.0.0.1" {
		t.Fatalf("loopback = %q, want 127.0.0.1", got)
	}
	if got := loopback(2); got != "127.0.0.2" {
		t.Fatalf("loopback = %q, want 127.0.0.2", got)
	}
}

func TestVectorSpecKeepsConnectorOnConsumerNetwork(t *testing.T) {
	source := swarmtypes.Service{Spec: swarmtypes.ServiceSpec{
		Annotations: swarmtypes.Annotations{
			Name: "control-link",
			Labels: map[string]string{
				block.BLOCK: "link-hash",
				block.LINK:  "dependency-hash",
				block.PATH:  "/mysql",
				block.TYPE:  block.SERVICE,
			},
		},
		TaskTemplate: swarmtypes.TaskSpec{
			ContainerSpec: &swarmtypes.ContainerSpec{},
			Networks: []swarmtypes.NetworkAttachmentConfig{
				{Target: "control-network", Aliases: []string{"com.microstacks.identity"}},
				{Target: "dependency-control", Aliases: []string{"com.microstacks.bridge"}},
			},
		},
	}}

	mapping := Map{Name: "site.example", Control: "site", Network: "vector-network"}
	spec := mapping.Spec(source, Slot(1))
	if len(spec.TaskTemplate.Networks) != 1 || spec.TaskTemplate.Networks[0].Target != "vector-network" {
		t.Fatalf("networks = %#v", spec.TaskTemplate.Networks)
	}
	if !named(spec.TaskTemplate.Networks[0], "com.microstacks.identity") {
		t.Fatalf("network aliases = %#v", spec.TaskTemplate.Networks)
	}
	if !linked(spec.Labels) {
		t.Fatalf("link metadata missing from labels: %#v", spec.Labels)
	}
	if _, found := spec.Labels[IndexLabel]; found {
		t.Fatalf("connector has vector index: %#v", spec.Labels)
	}
	if got := envValue(spec.TaskTemplate.ContainerSpec, "INSTANCE"); got != "" {
		t.Fatalf("connector INSTANCE = %q", got)
	}
	if len(spec.TaskTemplate.ContainerSpec.Mounts) != 0 {
		t.Fatalf("connector flow state mounts = %#v", spec.TaskTemplate.ContainerSpec.Mounts)
	}
}

func TestLinkBlockDoesNotRequireVector(t *testing.T) {
	link := swarmtypes.Service{
		ID: "link",
		Spec: swarmtypes.ServiceSpec{Annotations: swarmtypes.Annotations{Labels: map[string]string{
			block.LINK: "dependency-hash",
		}}},
	}
	if missingVector(link, map[string]bool{}) {
		t.Fatal("link block requires a vector")
	}

	service := swarmtypes.Service{ID: "service"}
	if !missingVector(service, map[string]bool{}) {
		t.Fatal("unmatched service block does not require a vector")
	}
	if missingVector(service, map[string]bool{"service": true}) {
		t.Fatal("matched service block requires another vector")
	}
}

func TestVectorSpecKeepsProviderOnIdentityNetwork(t *testing.T) {
	source := swarmtypes.Service{Spec: swarmtypes.ServiceSpec{
		Annotations: swarmtypes.Annotations{
			Name: "dependency-router",
			Labels: map[string]string{
				block.BLOCK: "dependency-hash",
				block.PATH:  "dependency.example",
				block.TYPE:  block.GATEWAY,
			},
		},
		TaskTemplate: swarmtypes.TaskSpec{ContainerSpec: &swarmtypes.ContainerSpec{}},
	}}

	mapping := Map{
		Name:    "dependency.example",
		Control: "dependency",
		Network: "dependency-network",
	}
	spec := mapping.Spec(source, Slot(1))
	if len(spec.TaskTemplate.Networks) != 1 {
		t.Fatalf("networks = %#v", spec.TaskTemplate.Networks)
	}
	if spec.TaskTemplate.Networks[0].Target != "dependency-network" || !named(spec.TaskTemplate.Networks[0], "com.microstacks.identity") {
		t.Fatalf("identity network = %#v", spec.TaskTemplate.Networks[0])
	}
}

func TestInternalParentsResolveSameStackLinkDestination(t *testing.T) {
	sources := []swarmtypes.Service{
		{Spec: swarmtypes.ServiceSpec{Annotations: swarmtypes.Annotations{Labels: map[string]string{
			block.BLOCK: "ollama-hash",
			block.PATH:  "/ollama",
			block.TYPE:  block.SERVICE,
		}}}},
		{Spec: swarmtypes.ServiceSpec{Annotations: swarmtypes.Annotations{Labels: map[string]string{
			block.BLOCK: "puller-hash",
			block.PATH:  "/puller",
			block.TYPE:  block.SERVICE,
		}}}},
		{Spec: swarmtypes.ServiceSpec{Annotations: swarmtypes.Annotations{Labels: map[string]string{
			block.BLOCK:  "link-hash",
			block.LINK:   "ollama-hash",
			block.PARENT: "/puller",
			block.PATH:   "/puller/ollama",
			block.TYPE:   block.SERVICE,
		}}}},
	}

	got := internalParents(sources)
	if len(got["ollama-hash"]) != 1 || got["ollama-hash"][0] != "puller-hash" {
		t.Fatalf("internalParents() = %#v", got)
	}
}

func TestVectorSpecExportsInternalLinkToParent(t *testing.T) {
	source := swarmtypes.Service{Spec: swarmtypes.ServiceSpec{
		Annotations: swarmtypes.Annotations{Labels: map[string]string{
			block.BLOCK: "ollama-hash",
			block.PATH:  "/ollama",
			block.TYPE:  block.SERVICE,
		}},
		TaskTemplate: swarmtypes.TaskSpec{ContainerSpec: &swarmtypes.ContainerSpec{Env: []string{
			"com.microstacks.block.endpoint.tcp.11434=root-hash",
		}}},
	}}
	mapping := Map{
		Name:    "example.com",
		Control: "example.com",
		Network: "map-network",
		parents: map[string][]string{"ollama-hash": {"puller-hash"}},
	}

	spec := mapping.Spec(source, Slot(1))
	got := envValue(spec.TaskTemplate.ContainerSpec, "com.microstacks.block.endpoint.tcp.11434")
	if got != "root-hash,puller-hash" {
		t.Fatalf("endpoint export = %q, want root-hash,puller-hash", got)
	}
}

func TestExportToPreservesVirtualPortAndAvoidsDuplicates(t *testing.T) {
	envs := []string{"com.microstacks.block.endpoint.tcp.4000=root-hash:80"}
	got := exportTo(exportTo(envs, []string{"parent-hash"}), []string{"parent-hash"})
	if len(got) != 1 || got[0] != "com.microstacks.block.endpoint.tcp.4000=root-hash:80,parent-hash:80" {
		t.Fatalf("exportTo() = %#v", got)
	}
}

func named(network swarmtypes.NetworkAttachmentConfig, alias string) bool {
	for _, current := range network.Aliases {
		if current == alias {
			return true
		}
	}
	return false
}

func TestVectorAddressUsesStableIndexes(t *testing.T) {
	tests := map[string]string{
		VectorAddress("example.com", "router-hash", block.GATEWAY, 1): "example.com",
		VectorAddress("example.com", "/", block.COMPONENT, 2):         "example.com/2",
		VectorAddress("example.com", "/mysql", block.SERVICE, 3):      "example.com/mysql/3",
	}
	for got, want := range tests {
		if got != want {
			t.Fatalf("VectorAddress = %q, want %q", got, want)
		}
	}
}

func TestWithinScopesDescendants(t *testing.T) {
	if !within("/api/cache", "/api") {
		t.Fatal("child was outside parent")
	}
	if within("/other", "/api") {
		t.Fatal("unrelated path was inside parent")
	}
	if !within("/api", "/api") {
		t.Fatal("path was outside itself")
	}
}
