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
	digest := "sha256:" + strings.Repeat("a", 64)
	for _, example := range []struct {
		input, registry, repository, ref string
	}{
		{"mysql", "registry-1.docker.io", "library/mysql", "latest"},
		{"mysql:8.4", "registry-1.docker.io", "library/mysql", "8.4"},
		{"localhost:5000/acme/mysql:v1", "localhost:5000", "acme/mysql", "v1"},
		{"mysql@" + digest, "registry-1.docker.io", "library/mysql", digest},
		{"mysql:8.4@" + digest, "registry-1.docker.io", "library/mysql", digest},
	} {
		target, err := locate(example.input)
		if err != nil {
			t.Fatalf("locate %s: %v", example.input, err)
		}
		if target.registry != example.registry || target.repository != example.repository || target.ref != example.ref {
			t.Errorf("locate %s = %s, %s, %s", example.input, target.registry, target.repository, target.ref)
		}
	}
}

func TestParse(t *testing.T) {
	found := parse(`Bearer realm="https://auth.docker.io/token",service="registry.docker.io",scope="repository:library/mysql:pull"`)
	want := challenge{realm: "https://auth.docker.io/token", service: "registry.docker.io", scope: "repository:library/mysql:pull"}
	if found != want {
		t.Fatalf("challenge = %+v, want %+v", found, want)
	}
}

func TestLoadAuthenticatesRegistry(t *testing.T) {
	t.Setenv("DOCKER_DEFAULT_PLATFORM", "linux/arm64")
	server := httptest.NewTLSServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if request.URL.Path == "/token" {
			if request.URL.Query().Get("service") != "fixture" || request.URL.Query().Get("scope") != "repository:library/mysql:pull" {
				t.Errorf("unexpected token query: %s", request.URL.RawQuery)
			}
			fmt.Fprint(writer, `{"access_token":"fixture-token"}`)
			return
		}
		if request.Header.Get("Authorization") != "Bearer fixture-token" {
			writer.Header().Set("WWW-Authenticate", `Bearer realm="https://`+request.Host+`/token",service="fixture"`)
			writer.WriteHeader(http.StatusUnauthorized)
			return
		}
		switch request.URL.Path {
		case "/v2/library/mysql/manifests/8.4":
			if request.Header.Get("Accept") != accept {
				t.Error("manifest request did not advertise supported media types")
			}
			fmt.Fprint(writer, `{"manifests":[{"digest":"sha256:amd","platform":{"architecture":"amd64","os":"linux"}},{"digest":"sha256:arm","platform":{"architecture":"arm64","os":"linux"}}]}`)
		case "/v2/library/mysql/manifests/sha256:arm":
			fmt.Fprint(writer, `{"config":{"digest":"sha256:config"}}`)
		case "/v2/library/mysql/blobs/sha256:config":
			fmt.Fprint(writer, `{"config":{"Cmd":["mysqld"]}}`)
		default:
			t.Errorf("unexpected registry request: %s", request.URL.Path)
			http.NotFound(writer, request)
		}
	}))
	t.Cleanup(server.Close)
	target := registry{client: server.Client(), registry: strings.TrimPrefix(server.URL, "https://"), repository: "library/mysql", ref: "8.4"}
	config, err := target.load()
	if err != nil {
		t.Fatal(err)
	}
	if len(config.Cmd) != 1 || config.Cmd[0] != "mysqld" {
		t.Fatalf("unexpected config: %+v", config)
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
