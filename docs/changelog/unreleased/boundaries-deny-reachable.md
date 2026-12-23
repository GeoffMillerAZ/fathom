### Added

- `fathom-lang boundaries` (provisional) takes `schema_version` 2 rules with `deny_reachable`, which forbids reaching a target through any chain of imports. A violation names one shortest chain per file with each step's file and line. Files whose walk cannot be vouched are listed as `undecided`.
