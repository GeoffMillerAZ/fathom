### Fixed

- Library capability reasons for record agreement state the uncompared file count as selected minus matched; Python, C, C++, Rust, Docker Compose and Kubernetes reasons no longer understate it (A8).
- The `Symbol.Key` doc comment and the `extract -rows` notes no longer claim a key is unique within a file: two Go `init` functions share one (A10).
- `fathom-lang pathfilters` no longer lists a path filter pattern as unused when a symlink in the checkout matches it (A11).
- `fathom-lang boundaries` discovery keeps a governed file whose name has non-ASCII letters or an apostrophe, and reports the rule unverified instead of clean (A21).
