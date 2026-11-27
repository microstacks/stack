// Copyright 2026 Infranet Technologies, PBC
// Author: Ashish Thakwani
// SPDX-License-Identifier: BUSL-1.1
// Change Date: Four years after first public distribution of this version under BUSL-1.1.
// Change License: MPL-2.0 (see LICENSE).

package component

import (
	"fmt"
	"testing"

	"github.com/microstacks/stack/backend"
	"github.com/microstacks/stack/block"
)

func TestExposeMapsHTTPPortToLoopbackPort(t *testing.T) {
	target := block.New(block.From("app:latest"), block.Path("/a"))
	target, err := block.Endpoint{Protocol: "tcp", Port: 4000}.Apply(target)
	if err != nil {
		t.Fatalf("endpoint Apply() returned error: %v", err)
	}

	target, err = expose(target, "4000")
	if err != nil {
		t.Fatalf("expose() returned error: %v", err)
	}

	endpoints := target.Inspect().Endpoints
	if len(endpoints) != 1 {
		t.Fatalf("endpoints = %#v, want one endpoint", endpoints)
	}
	if got, want := endpoints[0].Port, uint16(4000); got != want {
		t.Fatalf("Port = %d, want %d", got, want)
	}
	if got, want := endpoints[0].Virtual, uint16(80); got != want {
		t.Fatalf("Virtual = %d, want %d", got, want)
	}
}

func TestComponentRoutingModeControlsTraefikPrefix(t *testing.T) {
	gatewayBlock := block.New(block.From("traefik:latest"), block.Kind(block.GATEWAY), block.Hash("gateway-hash"))
	var err error
	for _, label := range []block.Label{
		{Key: block.VIRTUALIZE, Value: "traefik.enable"},
		{Key: block.ENABLE, Value: "true"},
		{Key: block.RULE, Value: "traefik.http.routers.%s.rule"},
		{Key: block.ROUTE, Value: "PathPrefix(`%s`)"},
		{Key: block.MIDDLEWARE, Value: "traefik.http.routers.%s.middlewares"},
		{Key: block.PORT, Value: "traefik.http.services.%s.loadbalancer.server.port"},
		{Key: block.REPLACE, Value: "traefik.http.middlewares.%s.replacePath.path"},
		{Key: block.STRIP, Value: "traefik.http.middlewares.%s.stripPrefix.prefixes"},
	} {
		gatewayBlock, err = label.Apply(gatewayBlock)
		if err != nil {
			t.Fatalf("gateway label Apply() returned error: %v", err)
		}
	}
	gateway := backend.Gateway{Block: gatewayBlock, Name: "demo.com"}

	tests := []struct {
		name       string
		path       string
		mode       block.Template
		middleware bool
		prefix     string
	}{
		{name: "top-level relative default", path: "/a", middleware: true, prefix: "/a"},
		{name: "nested relative default", path: "/a/y", middleware: true, prefix: "/a/y"},
		{name: "relative explicit", path: "/a/x", mode: block.Relative{}, middleware: true, prefix: "/a/x"},
		{name: "absolute", path: "/a", mode: block.Absolute{}},
	}

	for index, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			hash := fmt.Sprintf("component-%d", index)
			target := block.New(
				block.From("app:latest"),
				block.Kind(block.COMPONENT),
				block.Path(test.path),
				block.Hash(hash),
				block.Gateway(gateway),
			)
			if test.mode != nil {
				target, err = test.mode.Apply(target)
				if err != nil {
					t.Fatalf("mode Apply() returned error: %v", err)
				}
			}
			updated, err := Component{}.Apply(target)
			if err != nil {
				t.Fatalf("Component.Apply() returned error: %v", err)
			}

			labels := updated.Inspect().Labels
			middleware := fmt.Sprintf("traefik.http.routers.%s.middlewares", hash)
			strip := fmt.Sprintf("traefik.http.middlewares.%s.stripPrefix.prefixes", hash)
			if test.middleware {
				if got := labels[middleware]; got != hash {
					t.Fatalf("middleware = %q, want %q", got, hash)
				}
				if got := labels[strip]; got != test.prefix {
					t.Fatalf("strip prefix = %q, want %q", got, test.prefix)
				}
				return
			}
			if got := labels[middleware]; got != "" {
				t.Fatalf("middleware = %q, want empty", got)
			}
			if got := labels[strip]; got != "" {
				t.Fatalf("strip prefix = %q, want empty", got)
			}
		})
	}
}

func TestComponentSkipsTraefikLabelsWithoutRouterTemplates(t *testing.T) {
	gatewayBlock := block.New(block.From("traefik:latest"), block.Kind(block.GATEWAY), block.Hash("gateway-hash"))
	var err error
	for _, label := range []block.Label{
		{Key: "traefik.enable", Value: "true"},
		{Key: "traefik.http.routers.microstacks-loopback.rule", Value: "PathPrefix(`/`)"},
		{Key: "traefik.http.routers.microstacks-loopback.service", Value: "microstacks-loopback"},
		{Key: "traefik.http.services.microstacks-loopback.loadbalancer.server.url", Value: "http://127.0.0.1:80"},
	} {
		gatewayBlock, err = label.Apply(gatewayBlock)
		if err != nil {
			t.Fatalf("Label.Apply() returned error: %v", err)
		}
	}
	gateway := backend.Gateway{Block: gatewayBlock, Name: "demo.com"}

	target := block.New(
		block.From("app:latest"),
		block.Kind(block.COMPONENT),
		block.Path("/api"),
		block.Hash("api-hash"),
		block.Gateway(gateway),
	)
	target, err = block.Endpoint{Protocol: "tcp", Port: 4000}.Apply(target)
	if err != nil {
		t.Fatalf("Endpoint.Apply() returned error: %v", err)
	}

	updated, err := Component{}.Apply(target)
	if err != nil {
		t.Fatalf("Component.Apply() returned error: %v", err)
	}

	labels := updated.Inspect().Labels
	for _, key := range []string{
		"traefik.enable",
		"traefik.http.routers.api-hash.rule",
		"traefik.http.routers.api-hash.middlewares",
		"traefik.http.services.api-hash.loadbalancer.server.port",
	} {
		if got := labels[key]; got != "" {
			t.Fatalf("label %s = %q, want empty without router templates", key, got)
		}
	}

	endpoints := updated.Inspect().Endpoints
	if len(endpoints) != 1 || endpoints[0].Virtual != 80 {
		t.Fatalf("endpoints = %#v, want loopback virtual port 80 preserved", endpoints)
	}
}
