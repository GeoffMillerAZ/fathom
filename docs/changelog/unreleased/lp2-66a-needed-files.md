### Added

- `fathom-lang needs -target FILE` (provisional) lists the tree files a TypeScript or JavaScript file needs, each with its reason (`import`, `embed` or `configuration`) and one shortest chain. The set is `complete`, or `unproven` with its stoppers and exit 1. `schema needs-target` prints its schema. `needs -provider` does not change.
