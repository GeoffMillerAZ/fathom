### Added

- `fathom-lang lockfile` reads `Cargo.lock` versions 3 and 4 (provisional): name, version, byte range, line, source class and whether a checksum is written. The dev, build and optional marks read `unknown` with reason `not-in-lockfile`.
