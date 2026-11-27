// Copyright 2026 Infranet Technologies, PBC
// Author: Ashish Thakwani
// SPDX-License-Identifier: BUSL-1.1
// Change Date: Four years after first public distribution of this version under BUSL-1.1.
// Change License: MPL-2.0 (see LICENSE).

package docker

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	engine "github.com/docker/docker/client"
	"github.com/microstacks/stack/block"
)

func TestConnect(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if request.URL.Path != "/_ping" {
			http.NotFound(writer, request)
			return
		}
		writer.Header().Set("API-Version", "1.47")
		_, _ = fmt.Fprint(writer, "OK")
	}))
	defer server.Close()

	client, err := Connect(server.URL)
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	if got := client.backend.DaemonHost(); got != server.URL {
		t.Fatalf("Docker host = %q, want %q", got, server.URL)
	}
}

func TestConnectRejectsUnavailableEndpoint(t *testing.T) {
	if _, err := Connect("tcp://127.0.0.1:1"); err == nil || !strings.Contains(err.Error(), "connect to Docker") {
		t.Fatalf("Connect() error = %v, want connection failure", err)
	}
}

func TestManagerUsesVirtualMachineAddress(t *testing.T) {
	backend, err := engine.NewClientWithOpts(engine.WithHost("tcp://127.0.6.7:1983"))
	if err != nil {
		t.Fatal(err)
	}
	client := Docker{backend: backend}
	address, err := client.manager()
	if err != nil {
		t.Fatal(err)
	}
	if address != "tcp://10.45.0.1:1983" {
		t.Fatalf("manager() = %q", address)
	}
}

func TestSetting(t *testing.T) {
	environment := []block.Env{{Key: "A", Value: "one"}, {Key: "B", Value: " two "}}
	if got := setting(environment, "B"); got != "two" {
		t.Fatalf("setting() = %q, want two", got)
	}
	if got := setting(environment, "missing"); got != "" {
		t.Fatalf("missing setting = %q", got)
	}
}
