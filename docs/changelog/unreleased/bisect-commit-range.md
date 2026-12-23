### Added

- `fathom-lang bisect -git DIR OLD..NEW` (provisional) walks the first-parent chain of a commit range from the object store, with no git binary, and names each flip by commit id. A shallow boundary, a missing object or an OLD that is off the chain prints a `refused` row with its reason.
