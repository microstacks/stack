<!-- Copyright 2026 Infranet Technologies, PBC; Author: Ashish Thakwani
SPDX-License-Identifier: BUSL-1.1
Change Date: Four years after first public distribution of this version under BUSL-1.1.
Change License: MPL-2.0 (see LICENSE). -->

# Microstacks Stack

Microstacks represents an application as a hierarchical stack of network
dependencies. Each dependency receives a stable loopback endpoint derived from
its position in that hierarchy. Application configuration therefore describes
relationships such as `wordpress/mysql`, rather than infrastructure-assigned
addresses.

This repository contains the Go API for defining Block Stacks and projecting
them into Docker as Vector Maps. The alpha release supports placement across
nodes in one Docker Swarm. Kubernetes and cross-cloud transports are outside
this release.

## Model

A Block Stack is a filesystem definition. Its router is the enclosure of one
root block; the root is either a component or a service.

```text
wordpress
|-- /          component  wordpress:7.0.2
`-- /mysql     service    mysql:9.7.1
```

Components virtualize routed transport paths. Services virtualize IP and port
addresses. The composition rules are:

```text
Router    -> Component | Service
Component -> Component | Service
Service   -> Service
```

A Vector Map is the running projection of a Block Stack. Scaling adds another
runtime execution, or vector, at the selected path while preserving its virtual
address.

## Go API

Building from source requires Go 1.26 or newer.

```go
package main

import (
	"log"

	"github.com/microstacks/stack/block"
	"github.com/microstacks/stack/component"
	"github.com/microstacks/stack/hub"
	"github.com/microstacks/stack/service"
)

func main() {
	repository, err := hub.Connect(".")
	if err != nil {
		log.Fatal(err)
	}

	wordpress, err := repository.Init("wordpress", block.Image{Name: "caddy", Version: "2"})
	if err != nil {
		log.Fatal(err)
	}

	root, err := wordpress.Root(component.Block(block.Image{
		Name: "wordpress", Version: "7.0.2",
	}))
	if err != nil {
		log.Fatal(err)
	}

	_, err = root.Stack(service.Block(
		block.Image{Name: "mysql", Version: "9.7.1"},
		block.Tag("mysql"),
	))
	if err != nil {
		log.Fatal(err)
	}

	if err := repository.Commit("wordpress"); err != nil {
		log.Fatal(err)
	}
}
```

Deploy the committed definition with the scheduler API:

```go
stacks, err := hub.Read(".", "wordpress")
if err != nil {
	log.Fatal(err)
}

engine, err := scheduler.Connect("")
if err != nil {
	log.Fatal(err)
}
defer engine.Close()

mapping, err := engine.Stage(
	stacks["wordpress"],
	scheduler.Name("wordpress.microstacks.local"),
	scheduler.Domain("wordpress.microstacks.local"),
)
if err != nil {
	log.Fatal(err)
}
if err := engine.Deploy(mapping); err != nil {
	log.Fatal(err)
}
```

Select a Swarm node by ID, hostname, or node IP when the whole map should run
there:

```go
if err := engine.Deploy(mapping, scheduler.Node("worker-1")); err != nil {
	log.Fatal(err)
}
```

The CLI can place individual vectors on different nodes after staging the
map. Worker Docker API endpoints are read from the
`com.microstacks.runtime.docker.endpoint` Swarm node label. Microstacks uses
that endpoint to pull images and prepare the selected node before updating
the Swarm service placement constraint.

Add `github.com/microstacks/stack/scheduler` to the imports in the complete
program. The sibling alpha CLI checkout maps this public module path locally:

```text
replace github.com/microstacks/stack => ../stack
```

## Development

```sh
go test ./...
go vet ./...
```

See [CONTRIBUTING.md](CONTRIBUTING.md) for release requirements and
[SECURITY.md](SECURITY.md) for vulnerability reporting.

## License

Copyright 2026 Infranet Technologies, PBC. Authored by Ashish Thakwani.

Stack is source-available under the [Business Source License 1.1](LICENSE).
It may be used for development and evaluation; production use requires a
separate license until the change date. Each version transitions to the
[Mozilla Public License 2.0](LICENSE-MPL) four years after it is first publicly
distributed under BSL. Third-party dependencies retain their own licenses.
