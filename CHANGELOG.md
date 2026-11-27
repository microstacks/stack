<!-- Copyright 2026 Infranet Technologies, PBC; Author: Ashish Thakwani
SPDX-License-Identifier: BUSL-1.1
Change Date: Four years after first public distribution of this version under BUSL-1.1.
Change License: MPL-2.0 (see LICENSE). -->

# Changelog

## v0.1.0-alpha.2

- Add Docker Swarm node selection for vector placement.
- Pull workload images and prepare the selected node.
- Start one idempotent privileged host agent per participating Swarm node.
- Keep multi-node data traffic on the existing trusted Swarm network.

## v0.1.0-alpha.1

- Define filesystem-backed Block Stacks through the public Go API.
- Project Block Stacks into single-host Docker Vector Maps.
- Support local vector deployment, scaling, inspection, logs, upgrade, and
  removal.
- Exclude Kubernetes and multi-host transport from the alpha release.
