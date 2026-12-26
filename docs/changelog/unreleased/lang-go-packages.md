### Added

- `pkg/lang` reads a file into symbols, references and declared facts, and says why a file was skipped or read incomplete. CUE and Timoni need an import of `pkg/lang/cue`, without which `.cue` files read `not-linked`.
- `lang.WithDialects` adds a dialect pack and `lang.WithExtractor` registers a Go extractor, and `pkg/lang/langtest` tests a pack. A pack or extractor dialect always reads `unmeasured`, and `-pack DIR` gives the same packs to `fathom-lang`.
- A read returns by a deadline of 30 seconds that a caller can lower, and then reads `Skipped` `read-deadline`, or `busy` while too many abandoned reads still run. A result carries `stop` when a memory or parse budget ended the read.
- `pkg/lang/supervise` reads files in a supervised child process from Go, using your own program or a `fathom-lang` binary pinned by digest (provisional). A killed read returns an incomplete result with its stop.
- `pkg/lang/view` answers which symbol holds a line or range, which symbols a range touches and how a file nests, with authored byte offsets and line and column ranges (provisional). An incomplete read gives `unknown`, never a guess.
- `pkg/depgraph` resolves declared dependency edges against a unit inventory and finds dependents, closures, cycles and shortest paths. It also computes deterministic input keys and writes DOT.
- `pkg/lang/coverage`, `pkg/lang/change` and `pkg/lang/export` let you compute coverage, review and read hazards on two trees and write CycloneDX 1.6 from Go. The first two are provisional.
