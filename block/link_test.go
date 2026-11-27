// Copyright 2026 Infranet Technologies, PBC
// Author: Ashish Thakwani
// SPDX-License-Identifier: BUSL-1.1
// Change Date: Four years after first public distribution of this version under BUSL-1.1.
// Change License: MPL-2.0 (see LICENSE).

package block

import "testing"

func TestStackAllowsCrossNetworkLinkWithoutBridge(t *testing.T) {
	parent := New(
		From("app:latest"),
		Path("/"),
		Network("demo-network"),
		Rank(0),
	)
	child := New(
		From("mysql:latest"),
		Tag("mysql"),
		Rank(1),
	)
	source := New(
		From("mysql:latest"),
		Path("/mysql"),
		Hash("source-hash"),
		Network("example-network"),
		Rank(1),
	)

	if _, err := parent.Stack(child, Link{Block: source}); err != nil {
		t.Fatalf("Stack() rejected cross-network link without bridge: %v", err)
	}
}

func TestStackAllowsCrossNetworkLinkWhenDestinationBridgesToSource(t *testing.T) {
	parent := New(
		From("app:latest"),
		Path("/"),
		Network("demo-network"),
		Bridge("example-network"),
		Rank(0),
	)
	child := New(
		From("mysql:latest"),
		Tag("mysql"),
		Rank(1),
	)
	source := New(
		From("mysql:latest"),
		Path("/mysql"),
		Hash("source-hash"),
		Network("example-network"),
		Rank(1),
	)

	if _, err := parent.Stack(child, Link{Block: source}); err != nil {
		t.Fatalf("Stack() rejected bridged link: %v", err)
	}
}

func TestStackAllowsSameNetworkLinkWithoutBridge(t *testing.T) {
	parent := New(
		From("app:latest"),
		Path("/"),
		Network("example-network"),
		Rank(0),
	)
	child := New(
		From("mysql:latest"),
		Tag("mysql"),
		Rank(1),
	)
	source := New(
		From("mysql:latest"),
		Path("/mysql"),
		Hash("source-hash"),
		Network("example-network"),
		Rank(1),
	)

	if _, err := parent.Stack(child, Link{Block: source}); err != nil {
		t.Fatalf("Stack() rejected same-network link: %v", err)
	}
}

func TestLinkWritesTargetHash(t *testing.T) {
	target := New(From("app:latest"), Path("/api"))
	source := New(From("app:latest"), Path("/source"), Hash("source-hash"))

	linked, err := Link{Block: source}.Apply(target)
	if err != nil {
		t.Fatalf("Apply() returned error: %v", err)
	}

	if linked.Inspect().Labels[LINK] != source.Inspect().Hash {
		t.Fatalf("expected unified link label %q, got %q", source.Inspect().Hash, linked.Inspect().Labels[LINK])
	}
	if Target(linked.Inspect().Labels) != source.Inspect().Hash {
		t.Fatalf("expected target hash %q, got %q", source.Inspect().Hash, Target(linked.Inspect().Labels))
	}
}

func TestLinkPreservesEndpointContract(t *testing.T) {
	target := New(From("app:latest"), Path("/mysql"))
	source := New(From("mysql:latest"), Path("/"), Hash("source-hash"))
	source, err := Endpoint{Protocol: "tcp", Port: 3306}.Apply(source)
	if err != nil {
		t.Fatalf("Endpoint.Apply() returned error: %v", err)
	}

	linked, err := Link{Block: source}.Apply(target)
	if err != nil {
		t.Fatalf("Apply() returned error: %v", err)
	}

	endpoints := linked.Inspect().Endpoints
	if len(endpoints) != 1 || endpoints[0].Protocol != "tcp" || endpoints[0].Port != 3306 {
		t.Fatalf("linked endpoints = %#v, want tcp/3306", endpoints)
	}
}

func TestLinksUsesHashAndSourceNetwork(t *testing.T) {
	gateway := New(From("gateway:latest"), Path("/gateway"), Hash("gateway-hash"), Network("consumer-network"))
	source := New(From("app:latest"), Path("/api"), Hash("same-hash"), Network("source-network"), Gateway(gateway))
	other := New(From("app:latest"), Path("/api"), Hash("same-hash"), Network("other-network"), Gateway(gateway))
	parent := New(From("consumer:latest"), Path("/"), Hash("parent-hash"), Network("consumer-network"), Gateway(gateway))
	linked := New(
		From("app:latest"),
		Path("/linked"),
		Hash("linked-hash"),
		Network("consumer-network"),
		Bridge("source-network"),
		Gateway(gateway),
	)
	linked, err := Link{Block: source}.Apply(linked)
	if err != nil {
		t.Fatalf("Apply() returned error: %v", err)
	}
	parent.spec().Children[linked.spec().Hash] = linked
	gateway.spec().Children[parent.spec().Hash] = parent

	sourceLinks, err := source.Links()
	if err != nil {
		t.Fatalf("source.Links() returned error: %v", err)
	}
	if len(sourceLinks) != 1 || sourceLinks[0].spec().Hash != linked.spec().Hash {
		t.Fatalf("source.Links() = %#v, want linked block", sourceLinks)
	}

	otherLinks, err := other.Links()
	if err != nil {
		t.Fatalf("other.Links() returned error: %v", err)
	}
	if len(otherLinks) != 0 {
		t.Fatalf("other.Links() = %#v, want no links across different network", otherLinks)
	}
}
