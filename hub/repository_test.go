// Copyright 2026 Infranet Technologies, PBC
// Author: Ashish Thakwani
// SPDX-License-Identifier: BUSL-1.1
// Change Date: Four years after first public distribution of this version under BUSL-1.1.
// Change License: MPL-2.0 (see LICENSE).

package hub

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/microstacks/stack/block"
	"github.com/microstacks/stack/component"
	links "github.com/microstacks/stack/link"
	"github.com/microstacks/stack/pack"
	"github.com/microstacks/stack/service"
	"github.com/microstacks/stack/source"
)

func TestRepositoryCommitsComposition(t *testing.T) {
	directory := t.TempDir()
	repository, err := Connect(directory)
	if err != nil {
		t.Fatal(err)
	}

	wordpress, err := repository.Init("wordpress", block.From("caddy:2"))
	if err != nil {
		t.Fatal(err)
	}
	root, err := wordpress.Root(component.Block(block.From("wordpress:7.0.2")))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := root.Stack(service.Block(block.From("mysql:9.7.1"), block.Tag("mysql"))); err != nil {
		t.Fatal(err)
	}

	location := filepath.Join(directory, "wordpress")
	if _, err := os.Stat(location); !os.IsNotExist(err) {
		t.Fatalf("uncommitted repository was written: %v", err)
	}
	if err := repository.Commit("wordpress"); err != nil {
		t.Fatal(err)
	}

	reloaded, err := Connect(directory)
	if err != nil {
		t.Fatal(err)
	}
	mysql, err := reloaded.Resolve("wordpress/mysql")
	if err != nil {
		t.Fatal(err)
	}
	if mysql.Inspect().Type != block.SERVICE || mysql.Inspect().Image.String() != "mysql:9.7.1" {
		t.Fatalf("mysql = %#v", mysql.Inspect())
	}
}

func TestRegistryPersistsBlockStack(t *testing.T) {
	registry, err := Connect(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	gateway, err := registry.Init("example.test", block.From("caddy:2"))
	if err != nil {
		t.Fatal(err)
	}
	root := block.New(block.From("redis:8"), block.Kind(block.SERVICE), block.Tag("redis"))
	root, err = block.Endpoint{Port: 6379, Protocol: "tcp"}.Apply(root)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := gateway.Root(root); err != nil {
		t.Fatal(err)
	}
	if err := registry.Commit("example.test"); err != nil {
		t.Fatal(err)
	}
	location := filepath.Join(registry.Root, "example.test")
	for _, name := range []string{pack.Stack, pack.Block} {
		if _, err := os.Stat(filepath.Join(location, name)); err != nil {
			t.Fatalf("%s was not persisted: %v", name, err)
		}
	}
	if _, err := os.Stat(filepath.Join(location, ".router")); !os.IsNotExist(err) {
		t.Fatalf("obsolete .router manifest was persisted: %v", err)
	}

	reloaded, err := Connect(registry.Root)
	if err != nil {
		t.Fatal(err)
	}
	current, err := reloaded.Resolve("example.test/")
	if err != nil {
		t.Fatal(err)
	}
	if current.Inspect().Image.String() != "redis:8" || current.Inspect().Type != block.SERVICE {
		t.Fatalf("root = %#v", current.Inspect())
	}
}

func TestRegistryLabelsRouterOnlyStack(t *testing.T) {
	registry, err := Connect(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := registry.Init("database", block.From("mysql:8")); err != nil {
		t.Fatal(err)
	}
	if err := registry.Commit("database"); err != nil {
		t.Fatal(err)
	}

	reloaded, err := Connect(registry.Root)
	if err != nil {
		t.Fatal(err)
	}
	gateway, err := reloaded.Gateway("database")
	if err != nil {
		t.Fatal(err)
	}
	want := block.MD5("database")
	if got := gateway.Inspect().Labels[block.STACK]; got != want {
		t.Fatalf("block stack hash = %q, want %q", got, want)
	}
}

func TestRegistryDeletesRootAndStack(t *testing.T) {
	registry, err := Connect(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	gateway, err := registry.Init("example.test", block.From("caddy:2"))
	if err != nil {
		t.Fatal(err)
	}
	if err := registry.Commit("example.test"); err != nil {
		t.Fatal(err)
	}
	root, err := gateway.Root(block.New(block.From("nginx:alpine"), block.Kind(block.COMPONENT)))
	if err != nil {
		t.Fatal(err)
	}
	location := filepath.Join(registry.Root, "example.test")
	if err := registry.Delete(root); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(location, pack.Block)); !os.IsNotExist(err) {
		t.Fatalf("root manifest remains after delete: %v", err)
	}
	if _, err := os.Stat(filepath.Join(location, pack.Stack)); err != nil {
		t.Fatalf("router manifest was removed with root: %v", err)
	}
	if err := registry.Delete(gateway); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(location); !os.IsNotExist(err) {
		t.Fatalf("Block Stack directory remains after delete: %v", err)
	}
}

func TestRegistryRestoresDependencies(t *testing.T) {
	registry, err := Connect(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	dependency, err := registry.Init("database", block.From("mysql:8"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := dependency.Root(block.New(block.From("mysql:8"), block.Kind(block.SERVICE))); err != nil {
		t.Fatal(err)
	}
	if err := registry.Commit("database"); err != nil {
		t.Fatal(err)
	}
	application, err := registry.Init("application", block.From("caddy:2"))
	if err != nil {
		t.Fatal(err)
	}
	linked := links.Block(block.New(block.From("mysql:8"), block.Kind(block.SERVICE), block.Tag("database")), dependency)
	if _, err := application.Root(linked); err != nil {
		t.Fatal(err)
	}
	if err := registry.Commit("application"); err != nil {
		t.Fatal(err)
	}

	reloaded, err := Connect(registry.Root)
	if err != nil {
		t.Fatal(err)
	}
	current, err := reloaded.Resolve("application/")
	if err != nil {
		t.Fatal(err)
	}
	if current.Inspect().Link == nil || current.Inspect().Link.Domain() != "database" {
		t.Fatalf("link = %#v", current.Inspect().Link)
	}
}

func TestCompileKeepsExternalDependencyWithoutSource(t *testing.T) {
	registry, err := Connect(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	dependency, err := registry.Init("database", block.From("mysql:8"))
	if err != nil {
		t.Fatal(err)
	}
	if err := registry.Commit("database"); err != nil {
		t.Fatal(err)
	}
	application, err := registry.Init("application", block.From("caddy:2"))
	if err != nil {
		t.Fatal(err)
	}
	linked := links.Block(block.New(block.From("mysql:8"), block.Kind(block.SERVICE), block.Tag("database")), dependency)
	if _, err := application.Root(linked); err != nil {
		t.Fatal(err)
	}
	if err := registry.Commit("application"); err != nil {
		t.Fatal(err)
	}
	if err := os.RemoveAll(filepath.Join(registry.Root, "database")); err != nil {
		t.Fatal(err)
	}

	current, manifests, err := build(filepath.Join(registry.Root, "application"), "application")
	if err != nil {
		t.Fatal(err)
	}
	stacks := map[string]Stack{"application": current}
	if err := compile(stacks, "application", manifests); err != nil {
		t.Fatal(err)
	}
	if got := block.Target(stacks["application"].Blocks[1].Inspect().Labels); got != block.MD5("database") {
		t.Fatalf("dependency target = %q, want %q", got, block.MD5("database"))
	}
}

func TestRegistryRestoresFilesystemDependency(t *testing.T) {
	root := t.TempDir()
	shared := filepath.Join(root, "shared")
	if err := os.MkdirAll(shared, 0755); err != nil {
		t.Fatal(err)
	}
	dependencies, err := Connect(shared)
	if err != nil {
		t.Fatal(err)
	}
	database, err := dependencies.Init("mysql", block.From("mysql:8"))
	if err != nil {
		t.Fatal(err)
	}
	if err := dependencies.Commit("mysql"); err != nil {
		t.Fatal(err)
	}

	registry, err := Connect(root)
	if err != nil {
		t.Fatal(err)
	}
	application, err := registry.Init("wordpress", block.From("caddy:2"))
	if err != nil {
		t.Fatal(err)
	}
	reference, err := source.Parse("../shared/mysql")
	if err != nil {
		t.Fatal(err)
	}
	target, err := registry.Lookup(reference, filepath.Join(root, "wordpress"))
	if err != nil {
		t.Fatal(err)
	}
	base := block.New(block.From("mysql:8"), block.Kind(block.SERVICE), block.Tag("mysql"))
	base, err = (block.Label{Key: source.Label, Value: reference.Value}).Apply(base)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := application.Root(links.Block(base, target)); err != nil {
		t.Fatal(err)
	}
	if err := registry.Commit("wordpress"); err != nil {
		t.Fatal(err)
	}
	if _, err := registry.Expose(
		"database",
		block.Reference{Block: target},
		block.Label{Key: source.Label, Value: reference.Value},
	); err != nil {
		t.Fatal(err)
	}
	if err := registry.Commit("database"); err != nil {
		t.Fatal(err)
	}

	manifest, err := pack.Read(filepath.Join(root, "wordpress", pack.Block))
	if err != nil {
		t.Fatal(err)
	}
	if manifest.Link != "mysql" || manifest.Labels[source.Label] != "../shared/mysql" {
		t.Fatalf("manifest link = %q, source = %q", manifest.Link, manifest.Labels[source.Label])
	}

	reloaded, err := Connect(root)
	if err != nil {
		t.Fatal(err)
	}
	current, err := reloaded.Resolve("wordpress/")
	if err != nil {
		t.Fatal(err)
	}
	if current.Inspect().Link == nil || current.Inspect().Link.Domain() != database.Domain() {
		t.Fatalf("link = %#v", current.Inspect().Link)
	}
	alias, err := reloaded.Gateway("database")
	if err != nil {
		t.Fatal(err)
	}
	if alias.Inspect().Link == nil || alias.Inspect().Link.Domain() != database.Domain() {
		t.Fatalf("alias link = %#v", alias.Inspect().Link)
	}

	folders, err := scan(filepath.Join(root, "wordpress"), "wordpress")
	if err != nil {
		t.Fatal(err)
	}
	expected, err := filepath.EvalSymlinks(filepath.Join(shared, "mysql"))
	if err != nil {
		t.Fatal(err)
	}
	if folders["mysql"] != expected {
		t.Fatalf("mysql location = %q", folders["mysql"])
	}
	if _, err := scan(filepath.Join(root, "database"), "database"); err != nil {
		t.Fatal(err)
	}
}
