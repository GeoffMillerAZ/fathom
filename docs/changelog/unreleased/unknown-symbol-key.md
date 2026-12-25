### Changed
- `fathom-lang closure`, `stoppers` and `paths` now exit 2 for a symbol key that a file read whole does not hold. The message names up to 10 keys that end in it. Before, they said the file was not read.
- `fathom-lang resolve` fills `candidates` on `not-found` with the symbols whose key ends in the asked name.
