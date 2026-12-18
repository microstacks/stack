// Copyright 2026 Infranet Technologies, PBC
// Author: Ashish Thakwani
// SPDX-License-Identifier: BUSL-1.1
// Change Date: Four years after first public distribution of this version under BUSL-1.1.
// Change License: MPL-2.0 (see LICENSE).

package vector

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	dockerclient "github.com/docker/docker/client"
)

func TestDiscoveryBridgeWaitsForSwarmStartup(t *testing.T) {
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1.47/networks/docker_gwbridge" {
			t.Errorf("unexpected Docker API path: %s", r.URL.Path)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		if calls.Add(1) == 1 {
			w.WriteHeader(http.StatusNotFound)
			_, _ = fmt.Fprint(w, `{"message":"network docker_gwbridge not found"}`)
			return
		}
		_, _ = fmt.Fprint(w, `{"Name":"docker_gwbridge","IPAM":{"Config":[{"Gateway":"172.19.0.1"}]}}`)
	}))
	defer server.Close()
	client := bridgeTestClient(t, server.URL)
	address, err := discoveryBridge(context.Background(), client)
	if err != nil || address != "172.19.0.1" || calls.Load() != 2 {
		t.Fatalf("gateway = %q, error = %v, calls = %d", address, err, calls.Load())
	}
}

func TestDiscoveryBridgeDoesNotRetryDockerErrors(t *testing.T) {
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		calls.Add(1)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusForbidden)
		_, _ = fmt.Fprint(w, `{"message":"network inspection not allowed"}`)
	}))
	defer server.Close()
	client := bridgeTestClient(t, server.URL)
	_, err := discoveryBridge(context.Background(), client)
	if err == nil || !strings.Contains(err.Error(), "network inspection not allowed") || calls.Load() != 1 {
		t.Fatalf("error = %v, calls = %d", err, calls.Load())
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := discoveryBridge(ctx, client); !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled lookup returned %v", err)
	}
}

func bridgeTestClient(t *testing.T, host string) *dockerclient.Client {
	t.Helper()
	client, err := dockerclient.NewClientWithOpts(dockerclient.WithHost(host), dockerclient.WithVersion("1.47"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = client.Close() })
	return client
}
