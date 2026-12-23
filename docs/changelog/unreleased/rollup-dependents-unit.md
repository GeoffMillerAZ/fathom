### Fixed

- `fathom-lang rollup -dependents` of a `go-module` unit now lists the units that use its packages, where it listed none and read complete. An id that is no unit of the tree is now a usage error.
