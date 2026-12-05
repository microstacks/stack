<!-- Copyright 2026 Infranet Technologies, PBC; Author: Ashish Thakwani
SPDX-License-Identifier: BUSL-1.1
Change Date: Four years after first public distribution of this version under BUSL-1.1.
Change License: MPL-2.0 (see LICENSE). -->

# Changelog

## v0.1.0-alpha.2

Added support for loading Block Stacks from public GitHub repositories over HTTPS.

## v0.1.0-alpha.1

Define your stack once and deploy it anywhere. This is the first public release
of Microstacks.

### Block Stack

A Block Stack is the filesystem definition of an application. It describes a
stack as a dependency hierarchy of router, component, and service blocks.

### Vector Map

A Vector Map is a deployment of a Block Stack. It lets you deploy and scale
individual block instances, called vectors, on a single node or across
multiple nodes.

### Capabilities

This alpha supports single-node and multi-node Docker Swarm deployments.

- `stack map`: Create a Block Stack and define its router.
- `stack mount`: Mount a component at an HTTP path.
- `stack import`: Add a service dependency to the stack.
- `stack deploy`: Deploy a Block Stack as a Vector Map, or stage it for later
  placement.
- `stack snap`: Place and start staged vectors on a selected node.
- `stack scale`: Stage one additional vector at an existing vector path.
