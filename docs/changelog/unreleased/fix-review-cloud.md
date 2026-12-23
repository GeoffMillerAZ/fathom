### Fixed

- `fathom-lang deps` now lists the file Node loads when a package export sends types to a declaration elsewhere, and reads unknown where no loaded file is found behind a package or alias declaration.
- `fathom-lang deps` reads `import type from'./a.js'` as a value import, and takes type-only from the syntax tree.
- `fathom-lang deps` no longer adds a run-time edge for `import()` in an `as`, `satisfies`, `implements` or type parameter position.
- Java context fingerprints hold each enclosing header up to its body, so a changed bound, supertype, record component or enclosing parameter changes them. Every Java context value changes once.
