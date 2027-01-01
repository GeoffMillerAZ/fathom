### Fixed

- Lockfile deltas keep unreadable versions out of version comparisons and report skipped files or directories as unknown. When a lockfile appears or disappears, a named package without a written version is listed as added or removed with its version marked unknown.
