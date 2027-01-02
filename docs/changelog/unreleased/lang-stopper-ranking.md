### Added

- `fathom-lang stoppers` reports why a file blocks verdicts and whether it may hide an arc to the tree. It shares a graph index across targets. Go callers can visit each target's stops with `depgraph.WalkStoppers`.
