### Added

- `fathom-lang check` reports each file's dialect, cleanliness, syntax error
  count and up to 50 positions, decided by the file alone. It reads a path as
  `extract` does. A file whose classification reads the tree (a YAML
  file under a `templates`, `tasks`, `handlers`, `defaults`, `vars`, `meta`,
  `roles`, `group_vars`, `host_vars` or `inventory` directory, which includes
  CloudFormation, Kubernetes and Helm templates, a role file, a CUE or Timoni
  module file) reports `check_state:"unobserved"` with reason
  `needs-tree-context`, and `-strict` does not fail for it. A dialect whose
  grammar exceeds the false-alarm limit reports `checked:false` with reason
  `grammar-false-alarms`. Strict mode fails for findings in a proven dialect.
  The Go reader exposes `Result.SyntaxErrors` and `SyntaxErrorCount` for the
  dialects that meet the limit. For TypeScript, TSX and Dockerfile, which do
  not, it exposes `SyntaxErrorCount` alone, which `extract` and `extract -rows`
  print as `syntax_error_count` when above zero: the places the grammar could
  not fit, no statement that the file is invalid (LX-53b).
