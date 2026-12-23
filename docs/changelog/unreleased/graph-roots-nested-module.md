### Fixed

- `graph`, `closure` and `paths` over several named roots no longer draw a Go import into a folder that has its own `go.mod`, or that sits under one. Such an import reads `cross-root-target-missing`.
