### Changed

- `fathom-lang check` now reads `partial`, not `unmeasured`, for Rust: rustc's parser graded it on pinned public code (reading `lx-3r-rust-check.md`). A clean Rust verdict can still miss a few forms rustc rejects, and `-strict` does not fail on a partial dialect.
