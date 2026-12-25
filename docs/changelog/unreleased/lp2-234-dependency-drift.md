### Added

- `fathom-lang rollup` (provisional) gives each `npm-package` unit a `drift` object. It lists the imported names no manifest of the package declares, with file and line, and the declared dependencies no file imports, as candidates with reasons. A name the root declares reads `declared-at-root` and a path alias reads `unknown-alias`. A package with an unread source file states `unused` as `null` and says why.
