### Added

- The Go dependency reader emits a candidate archive pin from a unique
  supported requirement and a matching payload checksum when the package
  identity passes the conservative Go path grammar. A file read that invoked
  a supplied resolver discloses it in `supplied_resolver`.
