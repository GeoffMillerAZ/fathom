### Fixed

- `fathom-lang check` no longer reads a Kubernetes manifest as clean when it uses a mapping or a sequence as a key, such as an unquoted `{{value}}`. The Kubernetes decoder refuses such a file.
