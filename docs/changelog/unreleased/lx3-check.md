### Added

- `fathom-lang check` reports each file's dialect, cleanliness, syntax error
  count and up to 50 positions, decided by the file alone. It reads a path as
  `extract` does. A file whose classification reads the tree (a chart
  template, a role file, a CUE or Timoni module file) reports
  `check_state:"unobserved"` with reason `needs-tree-context`. A dialect whose
  grammar exceeds the false-alarm limit reports `checked:false` with reason
  `grammar-false-alarms`. Strict mode fails for findings in a proven dialect.
  The Go reader exposes `Result.SyntaxErrors` and `SyntaxErrorCount` for the
  dialects that meet the limit.
