### Added

- `fathom-lang extract -archive` (provisional) reads tarballs without extracting them and writes resumable JSON Lines with a header and footer, with the `archive` schema. `pkg/lang/supervise` adds `OpenArchive`, `WriteArchive`, `ResumeArchive` and `ValidateArchive`.
