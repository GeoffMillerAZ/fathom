### Changed

- `fathom-lang` errors for a file it cannot open or read no longer hold a local path the caller did not type, or the operating system's text. They name the path relative to the root and one class: `no such file`, `permission denied`, `not a directory`, `is a directory` or `read failed`, as in `open missing.go: no such file`. `pkg/lang` adds `PublicReadError` (provisional).
