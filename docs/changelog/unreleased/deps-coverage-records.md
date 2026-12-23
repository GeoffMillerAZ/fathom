### Added

- `fathom-lang deps` JSON has a `coverage` list per file, and `deps -rows` has `coverage` rows: one record per edge kind that reads `vouched`, `partial` or `unvouched`, with its grounds (provisional). `deps.ProjectFileCoverage`, `deps.CoverageRows` and `deps.RowCoverage` are the library forms. `rows_version` stays 2. Only `import` can read `vouched`: the other kinds were not measured, and no reader reads a program start for `exec`.
