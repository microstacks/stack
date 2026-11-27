<!-- Copyright 2026 Infranet Technologies, PBC; Author: Ashish Thakwani
SPDX-License-Identifier: BUSL-1.1
Change Date: Four years after first public distribution of this version under BUSL-1.1.
Change License: MPL-2.0 (see LICENSE). -->

# Contributing

Contributions should preserve the alpha release boundary: one Docker host,
filesystem Block Stacks, and Docker Vector Maps. Discuss broader architecture
changes before implementation.

Follow `guidelines.md`. In particular, use focused types, meaningful
single-word names, and APIs with at most one required parameter plus options.

Before submitting a change, run:

```sh
gofmt -w ./path/to/changed.go
go test ./...
go vet ./...
```

Add unit coverage for new behavior. Changes to deployment behavior also need a
focused end-to-end test in the CLI repository.
