// Copyright 2026 Infranet Technologies, PBC
// Author: Ashish Thakwani
// SPDX-License-Identifier: BUSL-1.1
// Change Date: Four years after first public distribution of this version under BUSL-1.1.
// Change License: MPL-2.0 (see LICENSE).

package hub

import (
	"fmt"
	"path"
	"strings"

	"github.com/microstacks/stack/block"
	links "github.com/microstacks/stack/link"
	"github.com/microstacks/stack/pack"
	"github.com/microstacks/stack/source"
)

type linkResolver func(string) (block.Block, error)

func relativeLink(value string) bool {
	return value == "." || value == ".." || strings.HasPrefix(value, "./") || strings.HasPrefix(value, "../")
}

func linkFolder(current block.Block) string {
	if current.Inspect().Type == block.GATEWAY {
		return "."
	}
	return path.Clean(strings.TrimPrefix(current.Inspect().Path, "/"))
}

func linkTarget(current block.Block) string {
	if current.Inspect().Type == block.GATEWAY {
		return pack.Stack
	}
	return linkFolder(current)
}

func compile(current Stack, manifests map[string]pack.File, remote linkResolver) error {
	targets := make(map[string]block.Block, len(current.Blocks))
	for _, instance := range current.Blocks {
		targets[linkTarget(instance)] = instance
	}
	for _, instance := range current.Blocks {
		address := instance.Inspect().Path
		if instance.Inspect().Type == block.GATEWAY {
			address = ""
		}
		file := manifests[address]
		ref := file.Link
		if file.Labels[source.Label] != "" {
			return fmt.Errorf("%s/%s: remove the legacy source label and put the relative path or public HTTPS URL in link", current.Name, linkTarget(instance))
		}
		if ref == "" {
			continue
		}
		var target block.Block
		var err error
		switch {
		case relativeLink(ref) && !strings.ContainsAny(ref, "\\?#"):
			destination := path.Join(linkFolder(instance), ref)
			if destination == ".." || strings.HasPrefix(destination, "../") {
				err = fmt.Errorf("cross-stack links require a public HTTPS URL")
			} else if target = targets[destination]; target == nil {
				err = fmt.Errorf("no block at %s", destination)
			}
		case strings.HasPrefix(ref, "https://"):
			target, err = remote(ref)
		default:
			err = fmt.Errorf("expected a relative block path (./ or ../) or a public HTTPS URL")
		}
		if err != nil {
			return fmt.Errorf("%s/%s: invalid link %q: %w", current.Name, linkTarget(instance), ref, err)
		}
		if _, err := links.Block(instance, target).Apply(instance); err != nil {
			return err
		}
		if _, err := (block.Label{Key: source.Label, Value: ref}).Apply(instance); err != nil {
			return err
		}
	}
	return nil
}

func publicLink(api github, catalog stackHub) linkResolver {
	cache := map[string]block.Block{}
	catalog.deploy = false
	return func(address string) (block.Block, error) {
		if target := cache[address]; target != nil {
			return target, nil
		}
		repository, found, err := catalog.resolve(address)
		if !found && err == nil {
			repository, found, err = remote(address)
		}
		if err != nil {
			return nil, err
		}
		if !found {
			return nil, fmt.Errorf("expected a public GitHub or StackHub HTTPS URL")
		}
		files, err := api.snapshot(repository)
		if err != nil {
			return nil, err
		}
		file, err := files.Read(pack.Stack)
		if err != nil {
			return nil, fmt.Errorf("read linked stack router: %w", err)
		}
		target, err := gateway(file, repository.name)
		if err != nil {
			return nil, err
		}
		cache[address] = target
		return target, nil
	}
}
