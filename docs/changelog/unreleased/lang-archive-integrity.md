### Added

- `fathom-lang extract -validate-archive FILE` checks a completed archive stream and reports file, error and incomplete counts. Use `-` for stdin.

### Fixed

- `fathom-lang extract -archive -out` checks each retained file row before resuming. Damaged rows and unfinished older streams with unchecked rows are refused. Complete older streams still validate.
