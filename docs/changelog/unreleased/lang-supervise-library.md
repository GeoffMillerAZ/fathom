### Added

- `pkg/lang/supervise` (provisional) reads files in a supervised child process from Go. The child is the embedder's own program, through `supervise.Hook()` in its main, or a `fathom-lang` binary pinned by digest. A killed read returns an Incomplete result with a Stop. With neither entry point it returns a typed error and reads nothing.
