<!-- Copyright 2026 Infranet Technologies, PBC; Author: Ashish Thakwani
SPDX-License-Identifier: BUSL-1.1
Change Date: Four years after first public distribution of this version under BUSL-1.1.
Change License: MPL-2.0 (see LICENSE). -->

# Contributing

The alpha CLI intentionally targets one Docker host. Keep command behavior
small, predictable, and aligned with the public `github.com/microstacks/stack`
API.

Before submitting a change, run:

```sh
gofmt -w ./path/to/changed.go
go test ./...
go vet ./...
```

Deployment changes require focused coverage under `e2e`. End-to-end tests must
clean up every Vector Map they create.
