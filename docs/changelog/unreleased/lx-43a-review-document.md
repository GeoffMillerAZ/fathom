### Added

- `fathom-lang review OLD NEW` (provisional) prints one versioned JSON document for a change between two directory trees, composed from the treedelta, delta, inventory and resource views: every skipped path with its reason, added, removed, changed and moved files, per-side completeness, exact Go symbol changes with residual counts, input pin changes with weakening, resource attribute class changes, and five properties that each read yes, no or unknown. Other dialects' symbols read unknown with a reason. `fathom-lang schema review` prints its schema.
