### Fixed

- `fathom-lang closure -rows` now accounts for the selected readers before reporting a node as unreached. A complete default walk has partial coverage because embed and build inputs are unmeasured. Import-only walks can still prove absence.
