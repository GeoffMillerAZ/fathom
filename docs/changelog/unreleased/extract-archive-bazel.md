### Fixed

- `fathom-lang extract -archive` (provisional) now reports the Bazel fetch facts and unresolved fetches that the same file reports when read from disk. Before this it listed none and called the file complete.
- `extract -archive -result-cache` is a usage error. The flag was accepted and did nothing.
