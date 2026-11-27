// Copyright 2026 Infranet Technologies, PBC
// Author: Ashish Thakwani
// SPDX-License-Identifier: BUSL-1.1
// Change Date: Four years after first public distribution of this version under BUSL-1.1.
// Change License: MPL-2.0 (see LICENSE).

package image

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/microstacks/stack/block"
)

func TestMetadataUsesCachedImage(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		switch {
		case request.URL.Path == "/_ping":
			writer.Header().Set("API-Version", "1.47")
			fmt.Fprint(writer, "OK")
		case strings.HasSuffix(request.URL.Path, "/images/example:1/json"):
			fmt.Fprint(writer, `{"Config":{"Entrypoint":["server"],"Cmd":["serve"],"Env":["KEY=value"],"ExposedPorts":{"3306/tcp":{}},"Volumes":{"/data":{}},"Labels":{"role":"db"}}}`)
		default:
			t.Errorf("unexpected request: %s", request.URL)
			http.NotFound(writer, request)
		}
	}))
	t.Cleanup(server.Close)
	defaults, err := Metadata(block.Image{Name: "example", Version: "1"}, "tcp://"+server.Listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	if len(defaults.Templates) != 4 || len(defaults.Volumes) != 1 || defaults.Volumes[0].Target != "/data" {
		t.Fatalf("defaults = %+v", defaults)
	}
	if command, ok := defaults.Templates[0].(block.Execute); !ok ||
		len(command.Command) != 1 || command.Command[0] != "server" || len(command.Args) != 1 || command.Args[0] != "serve" {
		t.Fatalf("entrypoint template = %#v", defaults.Templates[0])
	}
	if endpoint, ok := defaults.Templates[1].(block.Endpoint); !ok ||
		endpoint.Port != 3306 || endpoint.Protocol != "tcp" {
		t.Fatalf("endpoint template = %#v", defaults.Templates[1])
	}
}

func TestLocate(t *testing.T) {
	target, err := locate("mysql:latest")
	if err != nil {
		t.Fatal(err)
	}
	if target.registry != "registry-1.docker.io" {
		t.Fatalf("registry = %s, want registry-1.docker.io", target.registry)
	}
	if target.repository != "library/mysql" {
		t.Fatalf("repository = %s, want library/mysql", target.repository)
	}
	if target.ref != "latest" {
		t.Fatalf("ref = %s, want latest", target.ref)
	}
}

func TestParse(t *testing.T) {
	challenge := parse(`Bearer realm="https://auth.docker.io/token",service="registry.docker.io",scope="repository:library/mysql:pull"`)
	if challenge["realm"] != "https://auth.docker.io/token" {
		t.Fatalf("realm = %s", challenge["realm"])
	}
	if challenge["service"] != "registry.docker.io" {
		t.Fatalf("service = %s", challenge["service"])
	}
	if challenge["scope"] != "repository:library/mysql:pull" {
		t.Fatalf("scope = %s", challenge["scope"])
	}
}

func TestChoose(t *testing.T) {
	manifest, err := choose([]descriptor{
		{Digest: "sha256:darwin", Target: &target{OS: "darwin", Architecture: "arm64"}},
		{Digest: "sha256:linux", Target: &target{OS: "linux", Architecture: "amd64"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if manifest.Digest != "sha256:linux" {
		t.Fatalf("digest = %s, want sha256:linux", manifest.Digest)
	}
}
