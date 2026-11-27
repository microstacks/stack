// Copyright 2026 Infranet Technologies, PBC
// Author: Ashish Thakwani
// SPDX-License-Identifier: BUSL-1.1
// Change Date: Four years after first public distribution of this version under BUSL-1.1.
// Change License: MPL-2.0 (see LICENSE).

package router

import (
	"testing"

	"github.com/microstacks/stack/backend"
	"github.com/microstacks/stack/block"
)

func TestRouterSkipsTraefikLabelsWithoutRouterTemplates(t *testing.T) {
	base := block.New(block.From("traefik:latest"), block.Kind(block.GATEWAY), block.Hash("gateway-hash"))
	var gateway block.Block = backend.Gateway{Block: base, Name: "test.localhost"}
	var err error
	for _, label := range []block.Label{
		{Key: "traefik.enable", Value: "true"},
		{Key: "traefik.http.routers.microstacks-loopback.rule", Value: "PathPrefix(`/`)"},
		{Key: "traefik.http.routers.microstacks-loopback.service", Value: "microstacks-loopback"},
		{Key: "traefik.http.services.microstacks-loopback.loadbalancer.server.url", Value: "http://127.0.0.1:80"},
	} {
		gateway, err = label.Apply(gateway)
		if err != nil {
			t.Fatalf("Label.Apply() returned error: %v", err)
		}
	}

	target := block.New(
		block.From("app:latest"),
		block.Kind(block.ROUTER),
		block.Hash("router-hash"),
		block.Gateway(gateway),
	)

	updated, err := Router{}.Apply(target)
	if err != nil {
		t.Fatalf("Router.Apply() returned error: %v", err)
	}

	labels := updated.Inspect().Labels
	for _, key := range []string{
		"traefik.enable",
		"traefik.http.routers.router-hash.rule",
		"traefik.http.services.router-hash.loadbalancer.server.port",
		"traefik.http.routers.router-hash.priority",
	} {
		if got := labels[key]; got != "" {
			t.Fatalf("label %s = %q, want empty without router templates", key, got)
		}
	}
}
