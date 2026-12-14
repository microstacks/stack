// Copyright 2026 Infranet Technologies, PBC
// Author: Ashish Thakwani
// SPDX-License-Identifier: BUSL-1.1
// Change Date: Four years after first public distribution of this version under BUSL-1.1.
// Change License: MPL-2.0 (see LICENSE).

package hub

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestStackHubReadsPinnedGitHubManifests(t *testing.T) {
	const revision = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	const tree = "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
	const githubURL = "https://github.com/git-owner/app?ref=" + revision
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/stacks/by-path/publisher/listing/deployment":
			if r.Method != http.MethodGet || r.Header.Get("Accept") != "application/json" || r.Header.Get("Authorization") != "" {
				t.Error("StackHub lookup must be an anonymous JSON GET")
			}
			fmt.Fprintf(w, `{"owner":"git-owner","repo":"app","commit":%q}`, revision)
		case "/repos/git-owner/app/commits/" + revision:
			fmt.Fprintf(w, `{"sha":%q,"commit":{"tree":{"sha":%q}}}`, revision, tree)
		case "/repos/git-owner/app/git/trees/" + tree:
			fmt.Fprint(w, `{"tree":[{"path":".stack","type":"blob","mode":"100644"},{"path":".block","type":"blob","mode":"100644"}]}`)
		case "/git-owner/app/" + revision + "/.stack":
			fmt.Fprint(w, `{"version":1,"type":"gateway","image":{"name":"caddy","version":"2"}}`)
		case "/git-owner/app/" + revision + "/.block":
			fmt.Fprint(w, `{"version":1,"type":"component","image":{"name":"nginx","version":"alpine"}}`)
		default:
			t.Errorf("unexpected request: %s", r.URL)
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	catalog := stackHub{endpoint: server.URL, client: server.Client()}
	api := github{endpoint: server.URL, raw: server.URL, client: server.Client()}
	for _, input := range []string{"stackhub.cloud/publisher/listing", "https://stackhub.cloud/publisher/listing", githubURL} {
		current, err := definition(api, catalog, input)
		if err != nil {
			t.Fatal(err)
		}
		if current.Name != "app" || current.Location != githubURL || len(current.Blocks) != 2 {
			t.Fatalf("%s resolved to %q, %q, %d blocks", input, current.Name, current.Location, len(current.Blocks))
		}
	}
}

func TestStackHubRejectsInvalidReferences(t *testing.T) {
	for _, input := range []string{
		"http://stackhub.cloud/owner/stack",
		"https://stackhub.cloud:443/owner/stack",
		"https://name:password@stackhub.cloud/owner/stack",
		"https://stackhub.cloud/owner",
		"stackhub.cloud/owner/stack/child",
		"stackhub.cloud/owner/stack?ref=main",
		"stackhub.cloud/owner/%2E%2E",
		"stackhub.cloud/owner/stack#section",
	} {
		if _, found, err := (stackHub{}).resolve(input); !found || err == nil {
			t.Errorf("accepted invalid StackHub input %q", input)
		}
	}
	for _, input := range []string{"./wordpress", "https://github.com/owner/repo", "https://stackhub.cloud.example/owner/stack"} {
		if _, found, err := (stackHub{}).resolve(input); found || err != nil {
			t.Errorf("claimed non-StackHub input %q", input)
		}
	}
}

func TestStackHubMarksOnlyDeployLookups(t *testing.T) {
	accepted := make(chan string, 2)
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		accepted <- r.Header.Get("Accept")
		if r.Method != http.MethodGet || r.URL.Path != "/api/stacks/by-path/owner/stack/deployment" {
			t.Errorf("unexpected lookup: %s %s", r.Method, r.URL)
		}
		fmt.Fprint(w, `{"owner":"owner","repo":"repo","commit":"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"}`)
	}))
	defer server.Close()
	for _, expected := range []string{"application/json", "application/vnd.stackhub.deploy+json"} {
		catalog := stackHub{endpoint: server.URL, client: server.Client(), deploy: expected != "application/json"}
		if _, found, err := catalog.resolve("stackhub.cloud/owner/stack"); !found || err != nil {
			t.Fatalf("resolve: found=%v, err=%v", found, err)
		}
		if mediaType := <-accepted; mediaType != expected {
			t.Fatalf("got lookup media type %q, want %q", mediaType, expected)
		}
	}
}

func TestStackHubRejectsUnpinnedSources(t *testing.T) {
	for _, tc := range []struct {
		slug, response, want string
		status               int
	}{
		{"private", "", "404", http.StatusNotFound},
		{"schema", "[]", "decode StackHub", http.StatusOK},
		{"floating", `{"owner":"git-owner","repo":"app","commit":"main"}`, "full commit SHA", http.StatusOK},
		{"external", `{"owner":"example.com/owner","repo":"app","commit":"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"}`, "GitHub repository", http.StatusOK},
	} {
		t.Run(tc.slug, func(t *testing.T) {
			server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(tc.status)
				fmt.Fprint(w, tc.response)
			}))
			defer server.Close()
			catalog := stackHub{endpoint: server.URL, client: server.Client()}
			_, err := definition(github{}, catalog, "stackhub.cloud/publisher/"+tc.slug)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("got %v, want error containing %q", err, tc.want)
			}
		})
	}
}
