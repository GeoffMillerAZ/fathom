### Added

- `fathom-lang deps` and `closure` take `-any-build` (provisional). It reads every Go build at once and marks the edges that only some builds have with `build_tagged`. Go callers use `deps.WithAnyGoBuild`.
