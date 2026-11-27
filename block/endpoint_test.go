// Copyright 2026 Infranet Technologies, PBC
// Author: Ashish Thakwani
// SPDX-License-Identifier: BUSL-1.1
// Change Date: Four years after first public distribution of this version under BUSL-1.1.
// Change License: MPL-2.0 (see LICENSE).

package block

import "testing"

func TestStackAllowsRoutedEndpointPortReuse(t *testing.T) {
	parent := New(From("app:latest"), Path("/"), Rank(0))
	first := route("first", 4000)
	second := route("second", 4000)

	if _, err := parent.Stack(first); err != nil {
		t.Fatalf("Stack(first) returned error: %v", err)
	}
	if _, err := parent.Stack(second); err != nil {
		t.Fatalf("Stack(second) returned error: %v", err)
	}
}

func TestStackRejectsServiceAfterRoutedEndpointPort(t *testing.T) {
	parent := New(From("app:latest"), Path("/"), Rank(0))
	component := route("api", 4000, 80)
	service := serve("mysql", 80)

	if _, err := parent.Stack(component); err != nil {
		t.Fatalf("Stack(component) returned error: %v", err)
	}
	if _, err := parent.Stack(service); err == nil {
		t.Fatal("Stack(service) succeeded, want endpoint conflict")
	}
}

func TestStackRejectsRoutedAfterServiceEndpointPort(t *testing.T) {
	parent := New(From("app:latest"), Path("/"), Rank(0))
	service := serve("mysql", 80)
	component := route("api", 4000, 80)

	if _, err := parent.Stack(service); err != nil {
		t.Fatalf("Stack(service) returned error: %v", err)
	}
	if _, err := parent.Stack(component); err == nil {
		t.Fatal("Stack(component) succeeded, want endpoint conflict")
	}
}

func TestStackRejectsServiceEndpointPortReuse(t *testing.T) {
	parent := New(From("app:latest"), Path("/"), Rank(0))
	first := serve("mysql", 3306)
	second := serve("postgres", 3306)

	if _, err := parent.Stack(first); err != nil {
		t.Fatalf("Stack(first) returned error: %v", err)
	}
	if _, err := parent.Stack(second); err == nil {
		t.Fatal("Stack(second) succeeded, want endpoint conflict")
	}
}

func TestStackChecksLinkedEndpointPorts(t *testing.T) {
	parent := New(From("app:latest"), Path("/"), Rank(0))
	service := serve("mysql", 80)
	source := route("source", 3306, 80)
	link := route("api", 0)

	if _, err := parent.Stack(service); err != nil {
		t.Fatalf("Stack(service) returned error: %v", err)
	}
	if _, err := parent.Stack(link, Link{Block: source}); err == nil {
		t.Fatal("Stack(link) succeeded, want endpoint conflict")
	}
}

func TestEndpointAddExplicitSelfUsesBlockHash(t *testing.T) {
	block := New(From("app:latest"), Path("/api"), Hash("self-hash"))
	block, _ = Endpoint{Protocol: "tcp", Port: 80}.Apply(block)

	updated, err := Endpoint{Protocol: "tcp", Port: 80}.Add(block)(block)
	if err != nil {
		t.Fatalf("Add() returned error: %v", err)
	}

	if got, want := updated.spec().Endpoints[0].String(), "com.microstacks.block.endpoint.tcp.80=self-hash"; got != want {
		t.Fatalf("endpoint = %q, want %q", got, want)
	}
}

func TestSeedExportsRootEndpointToGateway(t *testing.T) {
	gateway := New(From("traefik:v3.4"), Kind(GATEWAY), Path("demo.com"), Hash("gateway-hash"))
	root := New(From("wordpress:latest"), Kind(COMPONENT), Path(ROOT), Hash("root-hash"), Gateway(gateway))
	root, _ = Endpoint{Protocol: "tcp", Port: 80}.Apply(root)

	updated, err := Seed(root)
	if err != nil {
		t.Fatalf("Seed() returned error: %v", err)
	}

	if got, want := updated.spec().Endpoints[0].String(), "com.microstacks.block.endpoint.tcp.80=gateway-hash"; got != want {
		t.Fatalf("endpoint = %q, want %q", got, want)
	}
}

func TestStackExportsRoutedEndpointToParentOnly(t *testing.T) {
	parent := New(From("app:latest"), Path("/"), Hash("parent-hash"), Kind(COMPONENT))
	child := route("api", 4000, 80)
	child.spec().Hash = "child-hash"

	updated, err := parent.Stack(child)
	if err != nil {
		t.Fatalf("Stack() returned error: %v", err)
	}

	if got, want := updated.spec().Endpoints[0].String(), "com.microstacks.block.endpoint.tcp.4000=parent-hash:80"; got != want {
		t.Fatalf("endpoint = %q, want %q", got, want)
	}
}

func TestEndpointStringIncludesVirtualPort(t *testing.T) {
	block := New(From("app:latest"), Path("/api"), Hash("parent-hash"))
	endpoint := Endpoint{Protocol: "tcp", Port: 4000, Virtual: 80, Block: "parent-hash"}
	updated, err := endpoint.Apply(block)
	if err != nil {
		t.Fatalf("Apply() returned error: %v", err)
	}

	if got, want := updated.spec().Endpoints[0].String(), "com.microstacks.block.endpoint.tcp.4000=parent-hash:80"; got != want {
		t.Fatalf("endpoint = %q, want %q", got, want)
	}
}

func TestEndpointParseVirtualPort(t *testing.T) {
	endpoint, err := Endpoint{}.Parse("com.microstacks.block.endpoint.tcp.4000=parent-hash:80")
	if err != nil {
		t.Fatalf("Parse() returned error: %v", err)
	}
	if got, want := endpoint.Port, uint16(4000); got != want {
		t.Fatalf("Port = %d, want %d", got, want)
	}
	if got, want := endpoint.Virtual, uint16(80); got != want {
		t.Fatalf("Virtual = %d, want %d", got, want)
	}
	if got, want := endpoint.Exports(), []string{"parent-hash"}; len(got) != len(want) || got[0] != want[0] {
		t.Fatalf("Exports() = %#v, want %#v", got, want)
	}
}

func TestStackAllowsServiceOnComponentRealPort(t *testing.T) {
	parent := New(From("app:latest"), Path("/"), Rank(0))
	component := route("api", 4000, 80)
	service := serve("worker", 4000)

	if _, err := parent.Stack(component); err != nil {
		t.Fatalf("Stack(component) returned error: %v", err)
	}
	if _, err := parent.Stack(service); err != nil {
		t.Fatalf("Stack(service) returned error: %v", err)
	}
}

func route(name string, port uint16, virtual ...uint16) Block {
	block := New(From("app:latest"), Tag(name), Kind(COMPONENT), Rank(1))
	if port == 0 {
		return block
	}
	endpoint := Endpoint{Protocol: "tcp", Port: port}
	if len(virtual) > 0 {
		endpoint.Virtual = virtual[0]
	}
	block, _ = endpoint.Apply(block)
	return block
}

func serve(name string, port uint16) Block {
	block := New(From("app:latest"), Tag(name), Kind(SERVICE), Rank(2))
	block, _ = Endpoint{Protocol: "tcp", Port: port}.Apply(block)
	return block
}
