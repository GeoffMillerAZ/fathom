### Fixed

- `fathom-lang links` reports an unknown `build_dockerfile` row for a Compose service whose `build` arrives through a merge key. Before, the row was missing.
- A build context that starts with `github.com/` reads as remote. A local directory written as `./github.com/` still reads as local.
