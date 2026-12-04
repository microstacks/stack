<!-- Copyright 2026 Infranet Technologies, PBC; Author: Ashish Thakwani
SPDX-License-Identifier: BUSL-1.1
Change Date: Four years after first public distribution of this version under BUSL-1.1.
Change License: MPL-2.0 (see LICENSE). -->

# Microstacks

Microstacks represents an application as a hierarchical stack of network
dependencies. Each dependency receives a stable loopback endpoint derived from
its position in that hierarchy. Application configuration therefore describes
relationships such as `wordpress/mysql`, rather than infrastructure-assigned
addresses.

This repository contains the Go API for defining Block Stacks and projecting
them into Docker as Vector Maps. The alpha release supports placement across
nodes in one Docker Swarm.

## Model

A Block Stack is a filesystem definition. This grammar describes its tree:

```text
<Router>    ::= "router" "(" <Root> ")"
<Root>      ::= <Component> | <Service>
<Component> ::= "component" "(" <Children> ")"
<Children>  ::= <Component> <Children> | <Service> <Children> | ""
<Service>   ::= "service" "(" <Services> ")"
<Services>  ::= <Service> <Services> | ""
```

Parentheses group child blocks; `""` denotes an empty child list.

- **Router:** The gateway for the stack. At deployment, it maps to an external
  domain name or IP address.
- **Root:** The single block at `/`. It can be a component or a service and is
  typically where you mount your application.
- **Component:** Virtualizes an application-layer endpoint, such as an HTTP path.
- **Service:** Virtualizes a transport-layer endpoint, such as a TCP port at a
  virtual IP address.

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
	"github.com/microstacks/stack/scheduler"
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

	if err := repository.Commit(wordpress.Domain()); err != nil {
		log.Fatal(err)
	}

	docker, err := scheduler.Connect("")
	if err != nil {
		log.Fatal(err)
	}
	defer docker.Close()

	mapping, err := docker.Stage(
		repository.Stacks[wordpress.Domain()],
		scheduler.Domain("wordpress.microstacks.local"),
	)
	if err != nil {
		log.Fatal(err)
	}
	if err := docker.Deploy(
		mapping,
		// scheduler.Node("worker-1"), // Place the whole map by node ID, hostname, or IP.
	); err != nil {
		log.Fatal(err)
	}
}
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
