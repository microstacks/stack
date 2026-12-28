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
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/microstacks/stack/block"
	links "github.com/microstacks/stack/link"
	"github.com/microstacks/stack/pack"
	"github.com/microstacks/stack/service"
	"github.com/microstacks/stack/source"
)

func TestLinksSurviveRenamedClone(t *testing.T) {
	repository, router, root := linkFixture(t)
	provider, err := root.Stack(service.Block(block.From("redis:alpine"), block.Tag("redis")))
	if err != nil {
		t.Fatal(err)
	}
	config, err := root.Stack(service.Block(block.From("alpine"), block.Tag("config")))
	if err != nil {
		t.Fatal(err)
	}
	for _, target := range []struct {
		name string
		ref  block.Block
	}{
		{"redis", provider}, {"root", root}, {"router", router},
	} {
		base := service.Block(block.From("redis:alpine"), block.Tag(target.name))
		if _, err := config.Stack(links.Block(base, target.ref)); err != nil {
			t.Fatal(err)
		}
	}
	if err := repository.Commit(router.Domain()); err != nil {
		t.Fatal(err)
	}
	folder := repository.Stacks[router.Domain()].Location
	git := func(dir string, args ...string) {
		t.Helper()
		cmd := exec.Command("git", args...)
		cmd.Dir = dir
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %s: %v\n%s", args[0], err, out)
		}
	}
	git(folder, "init", "-q")
	git(folder, "add", ".")
	git(folder, "-c", "user.name=Fixture", "-c", "user.email=fixture@example.com", "-c", "commit.gpgSign=false", "commit", "-qm", "fixture")
	for _, name := range []string{"renamed-checkout", "checkout with spaces"} {
		clone := filepath.Join(t.TempDir(), name)
		git(folder, "clone", "-q", folder, clone)
		for _, link := range []struct{ name, ref, target string }{
			{"redis", "../../redis", "redis"}, {"root", "../..", "."}, {"router", "../../.stack", ".stack"},
		} {
			file, err := pack.Read(filepath.Join(clone, "config", link.name, pack.Block))
			if err != nil || file.Link != link.ref || file.Labels[source.Label] != "" {
				t.Fatalf("%s: link = %q, source label = %q, error = %v", link.name, file.Link, file.Labels[source.Label], err)
			}
			dir, err := Connect(clone)
			if err != nil {
				t.Fatal(err)
			}
			b, err := dir.Resolve(name + "/config/" + link.name)
			if err != nil || b.Inspect().Link == nil || linkTarget(b.Inspect().Link) != link.target {
				t.Fatalf("%s: target = %v, error = %v", name, b, err)
			}
		}
		if _, err := Resolve(clone, "custom-deployment-name"); err != nil {
			t.Fatal(err)
		}
	}
}

func TestManifestRejectsLegacyAndFilesystemLinks(t *testing.T) {
	repository, router, root := linkFixture(t)
	_, err := root.Stack(service.Block(block.From("redis:alpine"), block.Tag("redis")))
	if err != nil {
		t.Fatal(err)
	}
	if err := repository.Commit(router.Domain()); err != nil {
		t.Fatal(err)
	}
	folder := repository.Stacks[router.Domain()].Location
	for _, ref := range []string{"example/redis", "/redis", "file:///tmp/redis", "../../other-stack", "./nonexistent"} {
		t.Run(ref, func(t *testing.T) {
			name := filepath.Join(folder, "redis", pack.Block)
			file, err := pack.Read(name)
			if err != nil {
				t.Fatal(err)
			}
			file.Link = ref
			if err := write(name, file); err != nil {
				t.Fatal(err)
			}
			if _, err := Resolve(folder); err == nil || !strings.Contains(err.Error(), "invalid link") {
				t.Fatalf("link %q accepted or returned wrong error: %v", ref, err)
			}
		})
	}
}

func TestPublicLinkUsesPublishedRouterWithoutImportingItsTree(t *testing.T) {
	const rev = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	const tree = "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
	const ref = "https://github.com/owner/provider?ref=" + rev
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/repos/owner/provider/commits/" + rev:
			fmt.Fprintf(w, `{"sha":%q,"commit":{"tree":{"sha":%q}}}`, rev, tree)
		case "/repos/owner/provider/git/trees/" + tree:
			fmt.Fprint(w, `{"tree":[{"path":".stack","type":"blob","mode":"100644"},{"path":".block","type":"blob","mode":"100644"}]}`)
		case "/owner/provider/" + rev + "/.stack":
			fmt.Fprint(w, `{"version":1,"type":"gateway","image":{"name":"caddy","version":"2"}}`)
		default:
			t.Errorf("unexpected request: %s", r.URL)
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	api := github{endpoint: server.URL, raw: server.URL, client: server.Client()}
	repository, router, root := linkFixture(t)
	target, err := publicLink(api, stackHub{})(ref)
	if err != nil {
		t.Fatal(err)
	}
	base := service.Block(block.From("caddy:2"), block.Tag("provider"))
	base, err = (block.Label{Key: source.Label, Value: ref}).Apply(base)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := root.Stack(links.Block(base, target)); err != nil {
		t.Fatal(err)
	}
	if err := repository.Commit(router.Domain()); err != nil {
		t.Fatal(err)
	}
	location := repository.Stacks[router.Domain()].Location
	file, err := pack.Read(filepath.Join(location, "provider", pack.Block))
	if err != nil || file.Link != ref || file.Labels[source.Label] != "" {
		t.Fatalf("persisted link %q, source label %q, error %v", file.Link, file.Labels[source.Label], err)
	}
	current, err := definition(api, stackHub{}, location)
	if err != nil {
		t.Fatal(err)
	}
	if len(current.Blocks) != 3 {
		t.Fatalf("resolved %d blocks, want 3", len(current.Blocks))
	}
	if got := current.Blocks[2].Inspect().Link; got == nil || got.Domain() != "provider" {
		t.Fatalf("resolved target %v", got)
	}
}

func linkFixture(t *testing.T) (*Repository, Gateway, block.Block) {
	t.Helper()
	repository, err := Connect(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	router, err := repository.Init("example", block.From("caddy:2"))
	if err != nil {
		t.Fatal(err)
	}
	root, err := router.Root(service.Block(block.From("alpine")))
	if err != nil {
		t.Fatal(err)
	}
	return repository, router, root
}
