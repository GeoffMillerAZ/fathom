### Added

- `fathom-lang rollup` (provisional) now answers for npm, yarn and pnpm workspaces at the root. It prints one `npm-package:<name>` unit per member and one `declared` edge per declared member dependency. Imports are not read, so those units and their `-dependents` answer read incomplete with `imports-not-read`, and the `dependents` object gains `incomplete`. A `declared` edge carries no `file_edges` or `member_files`.
