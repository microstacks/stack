<!-- Copyright 2026 Infranet Technologies, PBC; Author: Ashish Thakwani
SPDX-License-Identifier: BUSL-1.1
Change Date: Four years after first public distribution of this version under BUSL-1.1.
Change License: MPL-2.0 (see LICENSE). -->

# Microstacks - Stack Management System

Microstacks represents a distributed system as a hierarchical structure with implicit network dependencies. Each dependency is addressed through a static virtual endpoint, independent of where it executes.

This allows distributed systems to be composed independently of the infrastructure on which they are deployed.

This repository provides the Go API for defining, deploying and scaling distributed systems. The alpha release supports deployment across multiple nodes within a Docker Swarm.

## Model

### Block

A block is the fundamental unit of composition in a distributed system. It is a container with its own virtual address space, within which its dependencies are addressed independently of their network locations.

Depending on its role within the hierarchy, a block can be a root, a component or a service.

#### Root

The root is the top-level block of a distributed system, represented by the path `/`, analogous to the root directory of a filesystem.

For example, your application can be mounted at the root.

A root can contain both components and services.

#### Component

A component is a block whose application namespace is mounted at a path within the namespace of its parent.

For example, the backend API of your application can be mounted at `/api`, making its endpoints accessible through the application's namespace.

Like a directory in a filesystem, a component can contain both components and services.

#### Service

A service is a block whose transport endpoint is mapped into the virtual address space of its parent.

For example, MySQL can be imported at `/api/mysql` as a service dependency of the backend API. The API communicates with MySQL through a virtual transport endpoint such as `127.0.0.1:3306`, independently of its network location.

A service is analogous to a file in a filesystem, with one exception: it can contain other services, but not components.

### Block Stack

A Block Stack is a declarative representation of a distributed system, consisting of a hierarchy of blocks organized like a filesystem.

Through recursive composition, entire distributed systems can be constructed from independently developed software.

```text
/                   Your App (root)
└── api             Backend API (component)
    └── mysql       MySQL (service)
```

Just as a filesystem hierarchy establishes how files are identified and accessed, a Block Stack establishes how its constituent blocks are identified and accessed.

The hierarchy defines both the functional structure of the system and the logical addressing relationships between its constituent blocks.

These relationships are established independently of deployment and remain unchanged regardless of how the blocks are distributed across the underlying infrastructure.

A Block Stack can therefore be stored, versioned, shared and reused as a software artifact.

#### Linking Blocks

Just as a filesystem allows a file or directory to be referenced through a symbolic link, a Block Stack allows a block to be referenced from multiple places within the hierarchy.

Suppose your application has an additional analytics component that requires access to the same MySQL database used by the backend API. Rather than importing another instance of MySQL, the analytics component can link to the existing MySQL block.

```text
/                               Your App (root)
├── api                         Backend API (component)
│   └── mysql                   MySQL (service)
└── analytics                   Analytics (component)
    └── mysql → /api/mysql      MySQL (link)
```

Both components can access the same MySQL instance through `127.0.0.1:3306` within their respective virtual address spaces, without knowing its network location or whether it is shared with another component.

Linking allows dependencies to be shared without duplicating their deployment or disturbing the structural hierarchy. Links must not introduce circular dependencies.

#### Config Files

On Docker Swarm, a `.block` or `.stack` can mount non-secret config files:

```json
"configs": [
  {
    "source": "./config/app.json",
    "target": "/etc/app/config.json"
  }
]
```

The source is relative to the manifest and must stay inside the stack directory
or repository. For a GitHub deployment, Stack fetches the file from the same
commit as the manifest, without cloning the repository. Each file must be at most
500 KiB. The target is an absolute file path in the container.

Swarm mounts the config read-only before the task starts. Stack reuses identical
content; changed content creates a new immutable config for the next deployment
or upgrade. Configs are retained for reuse and rollback; unused versions labeled
`com.microstacks.config=true` can be removed with `docker config rm`. Use a
separate secret mechanism for passwords and tokens, and a writable volume for
settings that an application needs to change at runtime.

### Router

All internal communication within a Block Stack takes place through virtual addresses that are local to their respective addressing contexts. These addresses are not reachable from the external network.

A router acts as a gateway between the virtual addressing environment of a Block Stack and the external world. It maps externally accessible endpoints to the virtual endpoints of the constituent blocks.

For example, a router associated with the domain `example.com` can expose the application and its components through a common namespace.

```text
example.com
├── /                   Your App
├── /api                Backend API
└── /analytics          Analytics
```

Internal dependencies, such as MySQL, remain accessible through their respective virtual address spaces without being exposed to the external network.

The router thus provides an external identity for the distributed system while preserving the location transparency of its internal blocks.

### Vector Map

A Block Stack defines the structure of a distributed system but does not specify where its constituent blocks execute.

When a Block Stack is deployed, its blocks are instantiated and their communication relationships are established through vectors. A vector represents the connectivity between a virtual endpoint and its underlying network location.

The collection of these vectors constitutes a Vector Map.

While a Block Stack defines the logical structure of a distributed system, a Vector Map represents its runtime topology.

Individual blocks can be deployed or relocated across machines without changing their logical addressing relationships. A service can be scaled by introducing additional instances within its virtual address space without changing the composition of the system.

The same Block Stack can therefore be deployed across different computing environments, each with its own Vector Map.

## Architectural Principles

- **Location Transparency:** Services are addressed independently of where they execute.
- **Structural Composition:** Network dependencies are implicit in the block hierarchy.
- **Portability:** Distributed systems can be represented, shared and reused as software artifacts.
- **Deployment Independence:** The composition of a system is independent of its runtime topology.
- **Backward Compatibility:** Existing software communicates through standard networking protocols without requiring new protocol implementations.

## Go API

Building from source requires Go 1.26 or newer.

Deployed vectors receive `MICROSTACKS_DEPLOY_HOST` with the selected hostname
or explicit IP address (bracketed for IPv6). This lets a router and an app
agree on the browser-facing host without changing their manifests.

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
