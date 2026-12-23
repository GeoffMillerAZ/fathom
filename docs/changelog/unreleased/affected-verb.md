### Added

- `fathom-lang affected` (provisional) prints what a set of changed files may reach: an exact `core`, the files that unread or partly read files add in `widened`, and those files in `stoppers`. Each file has its role, so tests are marked. Go callers use `compose.ComputeAffected`.
