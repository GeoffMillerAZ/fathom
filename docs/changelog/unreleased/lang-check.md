### Added

- `fathom-lang check` reports each file's syntax verdict and error positions, and also checks the shape of GitHub Actions workflows. A file it cannot decide is never called clean, and `-strict` does not fail on partial dialects such as Rust and GitLab CI.
