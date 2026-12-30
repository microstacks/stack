// Copyright 2026 Infranet Technologies, PBC
// Author: Ashish Thakwani
// SPDX-License-Identifier: BUSL-1.1
// Change Date: Four years after first public distribution of this version under BUSL-1.1.
// Change License: MPL-2.0 (see LICENSE).

package hub

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/microstacks/stack/block"
)

func TestGitHubReadsPinnedBlockStack(t *testing.T) {
	const prefix = "/repos/user/wordpress"
	const revision = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	const tree = "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
	reply := fmt.Sprintf(`{"sha":%q,"commit":{"tree":{"sha":%q}}}`, revision, tree)
	manifests := map[string]string{
		".stack":                 `{"version":1,"type":"gateway","image":{"name":"caddy","version":"2"}}`,
		".block":                 `{"version":1,"type":"component","name":"/","image":{"name":"wordpress","version":"7.0.2"},"configs":[{"source":"./config/site.json","target":"/etc/site.json"}]}`,
		"mysql/.block":           `{"version":1,"type":"service","name":"mysql","image":{"name":"mysql","version":"9.7.1"}}`,
		"dashboard/.block":       `{"version":1,"type":"component","name":"dashboard","image":{"name":"nginx","version":"alpine"},"configs":[{"source":"../config/site.json","target":"/etc/dashboard.json"}]}`,
		"dashboard/mysql/.block": `{"version":1,"type":"service","name":"mysql","image":{"name":"mysql","version":"9.7.1"},"link":"../../mysql"}`,
	}
	const config = "{\"site\":\"pinned\"}\n"
	var heads, pinned, fetched, configs atomic.Int32
	server := httptest.NewTLSServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if request.Method != http.MethodGet {
			t.Errorf("unexpected method %s", request.Method)
			http.Error(writer, "expected GET", http.StatusMethodNotAllowed)
			return
		}
		endpoint := request.URL.Path
		switch endpoint {
		case prefix + "/commits":
			if request.URL.Query().Get("per_page") != "1" {
				t.Errorf("unexpected commit query %s", request.URL.RawQuery)
			}
			heads.Add(1)
			fmt.Fprintf(writer, "[%s]", reply)
		case prefix + "/commits/" + revision:
			pinned.Add(1)
			fmt.Fprint(writer, reply)
		case prefix + "/git/trees/" + tree:
			if request.URL.Query().Get("recursive") != "1" {
				t.Errorf("unexpected tree query %s", request.URL.RawQuery)
			}
			var entries []map[string]string
			for manifest := range manifests {
				entries = append(entries, map[string]string{"path": manifest, "type": "blob", "mode": "100644"})
			}
			entries = append(entries,
				map[string]string{"path": "config/site.json", "type": "blob", "mode": "100644"},
				map[string]string{"path": "README.md", "type": "blob", "mode": "100644"},
				map[string]string{"path": "docs/sample/.block", "type": "blob", "mode": "100644"},
			)
			json.NewEncoder(writer).Encode(map[string]any{"tree": entries})
		default:
			if name, found := strings.CutPrefix(endpoint, "/user/wordpress/"+revision+"/"); found {
				if name == "config/site.json" {
					if request.Header.Get("Authorization") != "" || request.URL.RawQuery != "" {
						t.Error("unexpected config credentials or query")
					}
					configs.Add(1)
					fmt.Fprint(writer, config)
					return
				}
				if content, found := manifests[name]; found {
					if request.URL.RawQuery != "" {
						t.Errorf("unexpected manifest query %s", request.URL)
					}
					fetched.Add(1)
					fmt.Fprint(writer, content)
					return
				}
			}
			t.Errorf("unexpected request %s", request.URL)
			http.NotFound(writer, request)
		}
	}))
	defer server.Close()
	api := github{endpoint: server.URL, raw: server.URL, client: server.Client()}
	first, err := definition(api, stackHub{}, "github.com/user/wordpress")
	if err != nil {
		t.Fatal(err)
	}
	if first.Name != "wordpress" || first.Location != "https://github.com/user/wordpress?ref="+revision {
		t.Fatalf("name = %q, location = %q", first.Name, first.Location)
	}
	reloaded, err := definition(api, stackHub{}, first.Location, "different-name")
	if err != nil {
		t.Fatal(err)
	}
	for _, current := range []Stack{first, reloaded} {
		if len(current.Blocks) != len(manifests) {
			t.Fatalf("got %d blocks, want %d", len(current.Blocks), len(manifests))
		}
		targets := map[string]block.Block{}
		for _, instance := range current.Blocks {
			targets[instance.Inspect().Path] = instance
		}
		if app := targets["/"]; app == nil || app.Inspect().Image.String() != "wordpress:7.0.2" {
			t.Fatalf("incorrect root: %v", app)
		}
		if service := targets["/mysql"]; service == nil || service.Inspect().Image.String() != "mysql:9.7.1" {
			t.Fatalf("incorrect MySQL service: %v", service)
		}
		for blockPath, target := range map[string]string{"/": "/etc/site.json", "/dashboard": "/etc/dashboard.json"} {
			files := targets[blockPath].Inspect().Configs
			if len(files) != 1 || string(files[0].Data) != config || files[0].Target != target {
				t.Fatalf("incorrect config for %s: %v", blockPath, files)
			}
		}
		link := targets["/dashboard/mysql"]
		if link == nil || link.Inspect().Link == nil || link.Inspect().Link.Inspect().Path != "/mysql" {
			t.Fatalf("incorrect MySQL link: %v", link)
		}
	}
	if heads.Load() != 1 || pinned.Load() != 1 || int(fetched.Load()) != 2*len(manifests) {
		t.Fatalf("unexpected requests: heads=%d pinned=%d manifests=%d", heads.Load(), pinned.Load(), fetched.Load())
	}
	if configs.Load() != 4 {
		t.Fatalf("expected four pinned config reads, got %d", configs.Load())
	}
}

func TestGitHubRejectsInvalidReferences(t *testing.T) {
	for _, address := range []string{
		"github.com/user",
		"https://github.com/user/repo/tree/main",
		"https://example.com/user/repo",
		"http://github.com/user/repo",
		"https://github.com/user/repo?ref=main",
		"https://name:password@github.com/user/repo",
		"github.com/user/..",
	} {
		if _, _, err := remote(address); err == nil {
			t.Errorf("accepted %q", address)
		}
	}
}

type githubRoundTripper func(*http.Request) (*http.Response, error)

func (transport githubRoundTripper) RoundTrip(request *http.Request) (*http.Response, error) {
	return transport(request)
}

func TestGitHubTokenStaysOnRESTAPI(t *testing.T) {
	t.Setenv("MICROSTACKS_GITHUB_TOKEN", " test-token ")
	api := githubAPI
	client := *api.client
	client.Transport = githubRoundTripper(func(request *http.Request) (*http.Response, error) {
		want := ""
		if request.URL.Host == "api.github.com" {
			want = "Bearer test-token"
		}
		if got := request.Header.Get("Authorization"); got != want {
			t.Errorf("unexpected Authorization header on %s", request.URL.Host)
		}
		if request.URL.Path == "/redirect" {
			return &http.Response{StatusCode: http.StatusFound, Status: "302 Found", Header: http.Header{"Location": {"https://example.test/"}}, Body: io.NopCloser(strings.NewReader(""))}, nil
		}
		if request.URL.Host == "example.test" && request.URL.Path == "/" {
			t.Error("followed a cross-host GitHub API redirect")
		}
		return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader("{}"))}, nil
	})
	api.client = &client
	if err := api.json("/metadata", &map[string]any{}); err != nil {
		t.Fatal(err)
	}
	if _, err := api.get(api.raw+"/public/.stack", ""); err != nil {
		t.Fatal(err)
	}
	if _, err := readRemote(api.client, "StackHub", "https://stackhub.cloud/listing", ""); err != nil {
		t.Fatal(err)
	}
	if err := api.json("/redirect", &map[string]any{}); err == nil {
		t.Fatal("expected cross-host redirect to fail")
	}
	api.endpoint = "https://example.test"
	if err := api.json("/metadata", &map[string]any{}); err != nil {
		t.Fatal(err)
	}
}

func TestGitHubReportsRateLimit(t *testing.T) {
	client := &http.Client{Transport: githubRoundTripper(func(_ *http.Request) (*http.Response, error) {
		headers := make(http.Header)
		headers.Set("X-RateLimit-Remaining", "0")
		headers.Set("X-RateLimit-Reset", "1234567890")
		return &http.Response{StatusCode: http.StatusForbidden, Status: "403 Forbidden", Header: headers, Body: io.NopCloser(strings.NewReader("{}"))}, nil
	})}
	_, err := readRemote(client, "GitHub", githubEndpoint+"/metadata", metadata)
	if err == nil || !strings.Contains(err.Error(), "API rate limit exhausted; reset epoch 1234567890") {
		t.Fatalf("unexpected error: %v", err)
	}
}
