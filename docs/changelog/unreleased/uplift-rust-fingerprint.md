### Added

- `fathom-lang extract` now gives Rust symbols `body_fingerprint`, `signature_fingerprint` and `context`, so a layout or comment edit can be told from a token edit (reading `lx-54r-rust-fingerprints.md`). Fields and enum variants read `field`; a file with a syntax error reads `no-exact-node`.
