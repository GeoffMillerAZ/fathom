### Added

- `fathom-lang serve` (provisional) answers `at`, `boundaries`, `closure`, `deps`, `extract`, `find`, `mentions`, `outline`, `window` and `describe` as JSON-RPC 2.0 over stdio, one object per line. A request that does not name the session's tree digest is refused.
- `pkg/lang/supervise.ServeStdio` and the `at`, `window`, `outline` and `find` report builders in `pkg/lang/view` (provisional).
