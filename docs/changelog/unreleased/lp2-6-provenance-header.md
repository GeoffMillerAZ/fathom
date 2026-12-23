### Added

- `fathom-lang facts`, `review`, `sbom` and `closure` carry a provisional
  provenance header: the reader identity, the binary digest and the tree and
  per-input content digests. It is the `provenance` field, and in `sbom` the
  `fathom:provenance` metadata property. `closure -format dot` has none. The
  identity digest is unknown when the build names no released version.
