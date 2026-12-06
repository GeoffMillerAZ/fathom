# F107 Go default-admission consumers

The independent F107 holdout admitted the built-in Go dependency reader. The comparison
uses default built-in Go reads, with explicit-Go-trust migration called
out where a report currently discloses that flag. A typed source
unknown can still stop a file or the view that reads it.

| Consumer | Output effect | Source |
|---|---|---|
| Dependency SDK and dialect registry | Built-in Go `Dialects().Measured` becomes true. `ReadFile` and `ReadFiles` report measured results and omit the synthetic unmeasured-reader unknown. `complete` can become true when every unknown clears. The measured route also receives LX-73a's admitted target handling. | `pkg/lang/deps/dialects.go`, `reader.go`, `result.go` |
| `fathom-lang deps` nested and row output | Go file metadata gains measured admission. The unmeasured-reader unknown disappears from the file or JSON Lines unknown rows. Flag-bearing callers see Go's `trusted` value become false. | `cmd/fathom-lang/deps.go`, `pkg/lang/deps/rows.go` |
| `closure` and `closure -reverse` | Go's reader-inserted stop leaves the affected nodes. `complete`, `tree_complete`, and emitted stoppers can improve, including DOT completeness. Reverse answers still need proof for all applicable incoming frontier nodes. When callers currently pass Go trust, Go paths leave the report's `trusted` list. | `cmd/fathom-lang/graph.go`, `closure.go` |
| `cycles` | Completeness and stopper fields reflect the measured Go reads. Directory boundaries and real unknowns still participate. Go paths leave the explicit-trust list for flag-bearing callers. | `cmd/fathom-lang/graph.go`, `cycles.go` |
| `paths` | The search can report stronger completeness or tree completeness once the Go evidence stopper leaves the relevant frontier. A directory target still ends its graph walk. Go paths leave the explicit-trust list for flag-bearing callers. | `cmd/fathom-lang/graph.go`, `paths.go` |
| `pathfilters` | The dependency unknown list loses the unmeasured Go entry. A result with full inventory, no missed path and no remaining unknown can reach `covered`. A known missed path still reports `missed`. Go entries leave `trusted` when callers formerly opted in. | `cmd/fathom-lang/pathfilters.go`, `pathfilters_graph.go` |
| `boundaries` | A complete measured Go file leaves `unverified`. Incomplete Go records carry measured admission and their remaining unknowns. A rule can become `clean` with matching files and no unknowns or violations. Violations take precedence, and `--strict` uses the resulting verdict. | `cmd/fathom-lang/boundaries.go`, `pkg/lang/deps/boundaries/evaluate.go` |
| `rollup` and `rollup -dependents` | Complete Go files remove their `member-incomplete` causes. Package and test unit completeness can propagate to module units. `dependents.incomplete_units` can shrink and the answer can become complete when every Go unit and unresolved edge condition clears. | `cmd/fathom-lang/rollup.go` |
| `review` | The CLI schedules Go dependency batches for changed files because it consults the measured dialect registry. The view can show comparable dependency-edge changes when needed sides read complete. It can report a detected difference in `properties.dependency_edges`. For a changed tree, equal complete comparisons alone do not establish global equality. | `cmd/fathom-lang/review.go`, `pkg/lang/view/review.go` |
| `facts` | The default Go `dependencies` rows gain the measured SDK metadata and its completeness changes. Go files also report the revised dependency capability evidence and reason. | `cmd/fathom-lang/facts.go` |
| Language metadata SDK, `dialects` and `capabilities` | The regenerated Go dependency evidence supplies the selected coverage, scope, reason and reading. The capability matrix recomputes dependent view states through existing evidence caps. Dialect rows carry the revised fact metadata. | `internal/langcapgen/generate.go`, `pkg/lang/capabilities.go`, `cmd/fathom-lang/main.go`, `capabilities.go` |

The capability matrix records Go graph evidence separately. The open
LX-40 reread owns the evidence for closure, cycles and paths. The
open LX-43 row owns the review evidence.

The declared-edge export reads edge pairs. The vendoring `needs` view
uses the Go union reader. Both use their existing proof rules.
