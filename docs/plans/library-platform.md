# Library platform: capability ahead of consumers

Status: proposed 2026-12-23. All rows entered open.

Grammar v2 (`docs/plans/README.md`). Prefix LP2- (no other plan uses it). Vision and waves: `docs/design/library-vision.md` (LP2-1), with its data in `docs/design/library-vision-data.json`. Design: `docs/design/library-platform.md` (LP2-1). Decision: ADR-121 (LP2-2). Builds on ADR-092, ADR-112, ADR-114, ADR-115, ADR-116, ADR-118 and ADR-119. Readings live under `docs/bench/readings/library-platform/`, one file per row, each opening with its verdict line. A row flips only through `fathom verify --service fathom --plan docs/plans/library-platform.md`.

Goal: the standalone library (`pkg/lang` with its `deps`, `iac`, `cue` and `view` packages, `pkg/depgraph`, the `fathom-lang` binary and the consumer helpers) becomes a platform that unrelated tools build on without the daemon. On owner direction, capability is built ahead of named consumers. Order follows the waves W0 to W6 of `docs/design/library-vision.md` section 6: the release first, then dependency, then priority, with every existing verb delivered to every kind of caller in W1. Never demand. Every surface still ships only with a measured reading and a wired first use.

## How to read this plan

| Item | Meaning |
|---|---|
| Rank, effort, risk, unlocks, reach, priority | From the capability ranking in `docs/design/library-vision-data.json`. Effort and risk run 1 to 5. Unlocks counts the use cases that need the capability directly or through a dependency. Reach sums those use cases' values (1 to 5). Priority is reach divided by effort plus risk. C37 to C41 were added after scoring and carry no score. |
| Waves | W0 to W6 of `docs/design/library-vision.md` sections 1 and 6, one plan section per wave. Every capability's dependencies sit in an earlier wave or earlier in the same wave. A capability split across waves lists its rows in each. |
| Fully specified rows | Every row not marked (split). A lane takes one without further design. |
| (split) rows | Before dispatch the integrator splits each into rows shaped like W1's, binds each part to a symbol new in its change, and marks the (split) row `[-]` with `disposition: refused` and a reason naming its parts, as LX-4 and LX-25 were split. In the same edit it rewrites every `needs` that names the split row to name the part it actually waits on (today: LP2-59 on LP2-54's first part). |
| Rows of other plans | Named in `needs` or by pointer, never copied. |

## Rules every row meets

| Rule | Requirement |
|---|---|
| Admission | A filed reading at the capability's preregistered bar against an oracle fathom does not own (a native tool, recorded output of one, or real history), plus a `fathom-lang` verb or a CI-tested recipe in `docs/use-cases/library-agent-cookbook.md`. Seeded mutants and property tests may add to that reading and never replace it. A symbol row whose Proof names a native oracle or a bar carries `certified_by: <the oracle test>, strength: conformance` (or `property` for a round-trip row), or has a paired (op) reading row it `needs`. Use counts come from public importer listings (the Go module index's importers page, GitHub dependents), are recorded and never cut anything (ADR-121). |
| Gaps are values | An operator's output coverage is the meet of the coverage of its read set (LP2-10). Each operator row carries a property test: delete a seeded arc or fact from an input marked vouched, and either the answer changes or the coverage drops. A row that answers "no" needs LP2-13. |
| Pit of success | No new public Go API or JSON field answers an absence-capable question with a bare bool or an implicitly empty list. Such answers are tri-state with grounds, and convenience helpers return an error on unknown. |
| Positions, not payloads | No value, string content or comment text leaves the library unless the caller reads its own bytes. A digest is emitted only for a file, a tree or a span holding no withheld scalar. Each new JSON field and each new digest joins the LP2-31 seeded-secret test. |
| Determinism | Byte-equal output on rerun and at one and four workers. |
| Compatibility | New output enters provisional or experimental, with its schema embedded, printed by `fathom-lang schema` and published as a test-held copy. For outputs that exist today, envelope fields are added at the top level beside the current fields and nothing moves under `payload`. Existing fields and closed sets only grow. An observable change carries a change note fragment in `docs/changelog/unreleased/`. |
| Closure budget | A row that adds a package re-reads the closure budget by the LL-M1 method under T19 in the same bundle, appends the stripped size to the closure reading, and adds the package to the closure test (`pkg/lang/closure_test.go`) with its own allowed set. |
| Go twin | A verb parses flags and calls a package function. No verb logic stays only in package main. |
| Move | A row that moves a function re-anchors, in the same landing, every row in `docs/plans/*.md` whose `symbol` and `package` name it, or keeps a same-name wrapper in the old package that the product still calls. Strict `fathom verify` passes on every plan file it touches. |
| Breadth first | A row lands when its own proof passes, and its surface is marked experimental. The (op) readings, further dialects and the smaller review notes (`docs/plans/library-tuning.md`) of a wave are worked in one tuning pass after the wave's rows are in place. Nothing is promoted without its reading (ADR-121 LV-D17). |
| Cut | A surface below its bar for two releases, or with a maintenance cost recorded in a decision, is cut (LP2-70). |

## Ranking

Sorted by priority. The Rows column names this plan's rows. The Reuses column names open or claimed rows of other plans that the capability builds on or replaces.

| Rank | Id | Capability | Layer | Effort | Risk | Unlocks | Reach | Priority | Wave | Rows | Reuses |
|---|---|---|---|---|---|---|---|---|---|---|---|
| 1 | C5 | Versioned fact-key catalog | facts | 3 | 2 | 42 | 174 | 34.8 | W1 | LP2-3 |  |
| 2 | C7 | Provenance and read receipts | output | 2 | 3 | 31 | 129 | 25.8 | W1 | LP2-5 to LP2-7 |  |
| 3 | C23 | Public composed graph builder | relate | 4 | 3 | 37 | 153 | 21.86 | W1 | LP2-8, LP2-9 | LX-41, LX-73h (re-anchored) |
| 4 | C6 | Coverage record: may absence be stated here | facts | 4 | 4 | 41 | 171 | 21.38 | W1 | LP2-4, LP2-10 to LP2-13 | HZ-3 (claimed), ADR-114 unknowns |
| 5 | C9 | File and unit role facts | facts | 3 | 3 | 31 | 127 | 21.17 | W2 | LP2-14 to LP2-16 | LX-44 (claimed), LX-41 |
| 6 | C4 | Lossless segmentation with lexical classes | read | 3 | 3 | 29 | 119 | 19.83 | W2 | LP2-17, LP2-18 |  |
| 7 | C18 | Stable symbol address | identity | 3 | 3 | 26 | 106 | 17.67 | W2 | LP2-19 to LP2-21 |  |
| 8 | C19 | Fingerprints for every ring-1 dialect | identity | 3 | 4 | 23 | 96 | 13.71 | W2 | LP2-22 | LX-54, LX-54e, LX-54j |
| 9 | C35 | Interchange writers | output | 3 | 3 | 18 | 77 | 12.83 | W1, W3 | LP2-23, LP2-24, LP2-65 | LX-3, LX-46 (claimed), LX-47, LX-49, PC-21 and EVX-2 (wrapped) |
| 10 | C26 | Sound reachability products | relate | 4 | 4 | 25 | 102 | 12.75 | W3 | LP2-25 to LP2-28, LP2-66 | LX-40, LX-40d, LX-40e |
| 11 | C27 | Universal structural delta | change | 5 | 3 | 17 | 72 | 9 | W4 | LP2-29, LP2-30, LP2-44, LP2-72 | LX-42, LX-43, LX-74d, LX-54e |
| 12 | C2 | Hostile-input read boundary | read | 3 | 3 | 13 | 52 | 8.67 | W1 | LP2-31 to LP2-34 |  |
| 13 | C13 | Provider catalog intelligence | facts | 3 | 4 | 13 | 58 | 8.29 | W4 | LP2-35 | HZ-4b, IF-13, IF-17 |
| 14 | C8 | Session and batch runtime | distribute | 3 | 3 | 12 | 48 | 8 | W1, W3 | LP2-36, LP2-38, LP2-37, LP2-39, LP2-71, LP2-78 | LREG-31, LREG-35, LREG-38 (superseded) |
| 15 | C15 | API surface facts | facts | 4 | 3 | 13 | 56 | 8 | W4 | LP2-40, LP2-41, LP2-67 |  |
| 16 | C17 | Policy-match and waiver facts | facts | 3 | 3 | 10 | 44 | 7.33 | W4 | LP2-42, LP2-43, LP2-68 | HZ-7 (deferred, superseded) |
| 17 | C21 | Symbol lineage across trees | identity | 2 | 2 | 7 | 27 | 6.75 | W2 | LP2-45 | LX-5b |
| 18 | C22 | Cross-format link families | relate | 4 | 3 | 11 | 45 | 6.43 | W3 | LP2-46 | LX-30, LX-40c, LX-50, LX-51 |
| 19 | C25 | Occurrences and binding candidates | relate | 4 | 3 | 11 | 44 | 6.29 | W3 | LP2-47 | LX-12, LX-55 |
| 20 | C12 | Infrastructure value facts | facts | 4 | 4 | 11 | 47 | 5.88 | W5 | LP2-48 | LX-25c, HZ-22 (deferred, superseded) |
| 21 | C20 | Canonical package identity | identity | 3 | 2 | 7 | 29 | 5.8 | W2 | LP2-49 | LX-47 |
| 22 | C29 | Change hazard classes | change | 4 | 3 | 8 | 37 | 5.29 | W2, W4 | LP2-77, LP2-50 | HZ-10, LX-43a, LIB-7, CV-7 to CV-9, CV-11, PR-2, FD-16 (wrapped) |
| 23 | C33 | Three-valued claim checker | claim | 4 | 4 | 8 | 34 | 4.25 | W2, W4 | LP2-79, LP2-51 | HZ-13, HZ-14 |
| 24 | C1 | Tagged release and pinned contract | distribute | 3 | 3 | 6 | 24 | 4 | W0, W1, W3 | LP2-52, LP2-69 | LIB-1, LIB-12, LL-M7, LP-1 |
| 25 | C30 | Edit receipt and precondition | change | 3 | 2 | 4 | 18 | 3.6 | W4 | LP2-53 |  |
| 26 | C14 | Literal call-site argument facts | facts | 3 | 3 | 5 | 20 | 3.33 | W3 | LP2-54 |  |
| 27 | C11 | Supply-chain and build-input facts | facts | 4 | 3 | 5 | 22 | 3.14 | W5 | LP2-55 | LX-26 (claimed) |
| 28 | C16 | Package, lockfile and licence facts | facts | 4 | 3 | 5 | 22 | 3.14 | W5 | LP2-56 | LX-48 |
| 29 | C10 | Path-pattern engine with per-system semantics | facts | 3 | 2 | 4 | 15 | 3 | W5 | LP2-57 | PF-2 (claimed) |
| 30 | C34 | Budgeted context-pack planner | output | 3 | 2 | 3 | 13 | 2.6 | W5 | LP2-58 | LREG-36 (deferred, superseded) |
| 31 | C24 | Cross-family key joins | relate | 3 | 4 | 4 | 17 | 2.43 | W5 | LP2-59 |  |
| 32 | C3 | Dialect depth and admission | read | 5 | 4 | 5 | 21 | 2.33 | track | LP2-60 | LX-13 to LX-16, LX-40e, LX-61, LX-62 |
| 33 | C31 | Typed mutant generator | change | 3 | 3 | 4 | 14 | 2.33 | W4 | LP2-61 | HZ-16 |
| 34 | C36 | Composed estate documents | output | 3 | 3 | 3 | 14 | 2.33 | W6 | LP2-62 | LREG-24 (deferred, superseded) |
| 35 | C32 | History walk and property-flip search | change | 3 | 2 | 3 | 11 | 2.2 | W4 | LP2-63 |  |
| 36 | C28 | Three-way alignment and splice | change | 4 | 4 | 2 | 7 | 0.88 | W6 | LP2-64 |  |
| - | C37 | Git tree source (added after scoring) | read | - | - | - | - | - | W3 | LP2-73 |  |
| - | C38 | Command entry points (added after scoring) | facts | - | - | - | - | - | W5 | LP2-74 |  |
| - | C39 | Agent configuration surface (added after scoring) | facts | - | - | - | - | - | W5 | LP2-75 | |
| - | C40 | Bring-up harness (added after scoring) | read | - | - | - | - | - | W1 | `language-bringup.md` LBU-1 to LBU-4, LBU-9 | |
| - | C41 | Version cohorts (added after scoring) | identity | - | - | - | - | - | W1 | `language-bringup.md` LBU-5 to LBU-8, LBU-10 | |

## Use cases by wave

A use case is complete when every capability it needs has landed the first slice the data set scored. A capability split across waves counts at the wave where that slice completes (C8 and C35 at W3, C29 and C33 at W4). A use case reads Ready only when its readiness probe passes (LP2-76). The appendix lists all of them.

| Wave | Capabilities | Use cases newly complete | Use cases complete in total |
|---|---|---|---|
| W0 | C1 (tag) | 0 | 0 |
| W1 | C5, C7, C23, C6, C2, then delivery: C8, C35, C1 | 0 | 0 |
| W2 | C19, C18, C4, C9, C20, C21, C29 (harvest), C33 (`cite`) | 0 | 0 |
| W3 | C26, C14, C35, C8, C37, C22, C25, C1 (wasm) | 8 | 8 |
| W4 | C27, C15, C17, C13, C31, C29, C30, C33, C32 | 18 | 26 |
| W5 | C12, C11, C16, C10, C24, C34, C38, C39 | 25 | 51 |
| W6 | C36, C28 | 5 | 56 |

W1 and W2 complete no use case by themselves. W1 delivers every existing verb to Go, CLI, JSON-RPC, MCP, npm and Python callers.

## Conflicts this plan resolves

LP2-2 rules each of these in the landing that records ADR-121.

| Conflict | Ruling |
|---|---|
| HZ-14 places the check kernel in `pkg/lang/check` and lets it import only `pkg/lang/iac`. `check` is a `fathom-lang` verb, and the design puts the kernel beside the claim checker. | HZ-14's package becomes `pkg/lang/claim` while the row is open, and its import clause becomes: imports only `pkg/lang`, `pkg/lang/iac` and `pkg/lang/coverage`. Arcs reach the kernel as caller data. |
| HZ-13 starts only on the owner's written ask. | ADR-121 cites the owner direction and amends HZ-13's gate clause. |
| Register rows held for a missing consumer (next table). | Each flips to `[-]` with `disposition: refused` and a reason naming its LP2 row. |
| LX-51 is deferred at a census share floor. Under ADR-121 a share floor no longer blocks a correct reader. | LP2-46 builds exact image-name matches and publishes the share. |
| `library-roadmap.md` stops adding public surface on 2027-05-04 if no outside module imports the library. | Struck by ADR-121. |
| The compatibility note keeps `pkg/depgraph` outside the surface until DEP-P1b. | `pkg/depgraph` and `pkg/depgraph/compose` enter at the provisional tier on the first library tag. `InputKey` keeps its byte compatibility. |
| Go reverse closures read 0% complete. | No row waits on it. LP2-26 publishes the exact core as it reads, and LP2-60 works the stoppers. |

| Row | Plan | Today | Superseded by |
|---|---|---|---|
| LREG-30 (HLP-5 complete read key) | `library-roadmap.md` | deferred | LP2-6, LP2-71 |
| LREG-31 (HLP-7 stdio mode) | `library-roadmap.md` | deferred | LP2-36 |
| LREG-35 (HLP-8 in-memory fact set) | `library-roadmap.md` | deferred | LP2-36, LP2-78 (one base tree and its overlays per session, no persistence) |
| LREG-38 (HLP-13 library MCP server) | `library-roadmap.md` | refused | LP2-38 |
| LREG-36 (HLP-14 context packer) | `library-roadmap.md` | deferred | LP2-58 |
| LREG-34 (HLP-10 generated clients) | `library-roadmap.md` | deferred | LP2-69 |
| LREG-10 (catalog diff as data) | `library-roadmap.md` | deferred | LP2-35 |
| LREG-12 (mutants as data) | `library-roadmap.md` | deferred | LP2-61 |
| LREG-17 (public Go API for hazard facts) | `library-roadmap.md` | deferred | LP2-50 |
| LREG-19 (interface diff for modules and charts) | `library-roadmap.md` | deferred | LP2-67 |
| LREG-24 (estate inventory in an air gap) | `library-roadmap.md` | deferred | LP2-62 |
| HZ-7 (suppressions as facts) | `change-hazards.md` | deferred | LP2-42 |
| HZ-22 (IAM policy document model) | `change-hazards.md` | deferred | LP2-48 |
| LX-51 (cross-family image links) | `library-excellence.md` | deferred | LP2-46 |

## W0. Release what exists

`realignment.md#LIB-1` (the tag over green Linux CI), `library-roadmap.md#LIB-12` (the hosted licence notice) and `lang-library.md#LL-M7` (an outside module builds from the tag) are driven first, by pointer, and LP-1 flips with them. The capability matrix's `treedelta` entry is corrected to shipped in LIB-1's landing.

- [ ] LP2-1 Land `docs/design/library-vision.md` from the vision draft, `docs/design/library-vision-data.json` (the scored capabilities and use cases the vision's ranks and waves recompute from), and the target-state design as `docs/design/library-platform.md` with a `Status: Accepted for build` line. Each design's decision-model line becomes a `## Decision models` heading so DP-41's `TestEveryNewRecordHasADecisionModelsSection` passes. The platform design keeps its two corrections: `check` is a verb with no package, and `pkg/depgraph/key.go` hashes cache inputs and is not a symbol-key grammar. Proof: `task validate` passes with the files present. {id: LP2-1, oracle: lexical, path: docs/design/library-platform.md, pattern: "^Status: Accepted for build"}
- [ ] LP2-2 Record ADR-121 with a `**Decision models.**` label. It records that capability is built ahead of consumers, that admission is a filed correctness reading against an oracle fathom does not own plus a wired first use and a measured closure cost, and that a surface is cut after two releases below its bar or on a recorded maintenance cost. It amends the clauses its clause map lists (among them P20, I69, ADR-115 decisions 1 to 3, F97, F99, ADR-063 O11, ADR-092 decision 10 and its revisit, ADR-099 decisions 1, 7 and 12, ADR-112 decisions 3 and 4, ADR-116 decision 4 and its MCP and index alternatives, ADR-118 LX-D2 (T18) and LX-D9, the revisits of ADR-114, ADR-118 and ADR-119, and the Node carve-out), and it promotes F100. It sets the three contract tiers and a contract version separate from the module version. The same landing applies both tables in "Conflicts this plan resolves" and the edit list for `docs/intent`, `docs/vision` and `docs/design`. If ADR-121 is taken at merge, take the next free number and edit this row in the same landing. Proof: strict `fathom verify` passes on every plan the landing touches, and plan lint reports no new warning. {id: LP2-2, oracle: lexical, path: ADR.md, pattern: "^## ADR-121: ", needs: LP2-1}

## W1. Trust, the open graph and every caller

### C5 Fact-key catalog

- [ ] LP2-3 Generate the fact-key catalog. Read the facts declarations of the 47 `doc.json` packs (two declare facts today: alertmanager and prometheus) and add the hand-written list that carries nearly every family: the Go emitters in `internal/extractor` (gha*, `k8sfacts.go`, `kustomize_facts.go`, `dockerfile_facts.go`) and `internal/iacfacts`. Each entry carries a key template (`kustomize.resources[].path`) separate from instance keys (`kustomize.resources.0.path`), its owning dialects and its tier. The template is an added field and instance keys stay as they are. The catalog is embedded data in the new standard-library-only leaf `pkg/lang/coverage`, and `fathom-lang keys` prints it with its digest. Proof: a gate test reads every key emitted across the pinned corpus outputs and fails on any key missing from the catalog. The catalog digest is byte-stable across two regenerations. Reading: `lp2-3-fact-catalog.md`, keys per family. {id: LP2-3, symbol: LoadFactCatalog, package: pkg/lang/coverage, reachable_from: cmdKeys, needs: LP2-2}

### C7 Provenance and read receipts

- [ ] LP2-5 Compute a tree digest: a framed SHA-256 over sorted (slash path, mode, content digest) of an `fs.FS`, as a pure function in `pkg/lang` with no new import. A snapshot is named by its digest, never by a commit. `treedelta` prints it for both sides beside its per-file digests. Proof: a property test over generated trees shows that one changed byte changes exactly that file's digest and the tree digest, a rename changes the tree digest, and listing order changes nothing. {id: LP2-5, symbol: DigestTree, package: pkg/lang, reachable_from: cmdTreeDelta}
- [ ] LP2-6 Add the reader identity and a provenance header. The identity is the library version, capability-matrix digest, catalog digest (LP2-3) and options digest. The binary digest is an informational field, because it differs by platform. The header adds the tree digest and per-input content digests to the output of `facts`, `review`, `sbom` and `closure` as an added top-level field. The identity is emitted, not yet used as a cache key. No result cache exists (`cache.go` holds only wazero's compilation cache), and LP2-71 adds one. Proof: changing any one identity component changes the identity digest (one table case per component), and the header is byte-equal on rerun. {id: LP2-6, symbol: ComputeReaderIdentity, package: pkg/lang, reachable_from: cmdFacts, needs: "LP2-3,LP2-5"}
- [ ] (op) LP2-7 Read reproducibility: `facts`, `review`, `sbom` and `closure` outputs from the same tag and tree digest on two machines and in two runs. Bar: zero differing bytes over the pinned corpus. {id: LP2-7, oracle: lexical, path: docs/bench/readings/library-platform/lp2-7-reproducible.md, pattern: "^LP2-7 verdict: PASS$", needs: "LP2-6,realignment.md#LIB-1"}

### C23 Public composed graph builder

- [ ] LP2-8 Move graph composition into the new package `pkg/depgraph/compose`. The composition in `cmd/fathom-lang/graph.go` (`buildGraph`, `loadGraph`, `readGraphTree`, `readGraphDeps`, `addDeps` and their helpers) and the rollup in `rollup.go` move to the library, and the CLI keeps only flags. `compose` imports `pkg/lang/view`, as `graph.go` does today, so `view` never imports `compose`. Complete and Stoppers semantics do not change. Unit rollup for Python, JavaScript and TypeScript stays `library-excellence.md#LX-41` and lands in compose after this row. In the same landing, re-anchor `dependency-edges.md#LX-73h` (`addDeps`, `package: cmd/fathom-lang`, reachable from `buildGraph`) to `pkg/depgraph/compose`, and strict verify passes on `dependency-edges.md`. Proof: every binary golden for `closure`, `cycles`, `paths`, `rollup`, `deps -tree` and the DOT outputs is byte-equal before and after, the new package has an API snapshot, and the closure budget is re-read. {id: LP2-8, symbol: BuildGraph, package: pkg/depgraph/compose, reachable_from: cmdClosure, needs: LP2-2}
- [ ] LP2-9 Build multi-root graphs. A caller declares each root by name, never by filesystem path (ADR-011). Every node keys by root name, and an arc crosses roots only where both sides declare the same package identity exactly. Until LP2-49 lands, identity is the manifest name `deps` already reads (Go module path, `package.json` name, Cargo package name), compared byte for byte. LP2-49 replaces it with the purl and re-runs these fixtures. Proof: seeded fixtures with matching, near-matching (case, version suffix) and absent identities. Bar: cross-root arcs on exact matches only, none on the others, and renaming a root changes no arc. {id: LP2-9, symbol: StitchRoots, package: pkg/depgraph/compose, reachable_from: cmdClosure, needs: LP2-8}

### C6 Coverage record

- [ ] LP2-10 Define the coverage record and its algebra in `pkg/lang/coverage`. A record holds a scope (file, unit or tree), a fact family, a state (vouched, partial or unvouched) and grounds from a closed code set, each code classed may-hide or cannot-hide. `MeetCoverage` is the only composition, so no join or second source raises coverage. An unrecognized code reads as the weakest state (may-hide, unvouched), and the contract says so. Notes gain a closed code beside their text. The algebra is exported so a third-party analysis computes coverage by the same rule. Proof: table tests for every code, a property test that the meet is commutative, associative, idempotent and monotone, and a seeded unknown code that reads unvouched. {id: LP2-10, symbol: MeetCoverage, package: pkg/lang/coverage, library: true, reason: "the algebra is the API third-party analyses call, and LP2-11 wires it into the deps verb", needs: LP2-3}
- [ ] LP2-11 Project dependency gaps into coverage. ADR-114 per-file unknowns, Complete, CompleteKinds, Skipped, Stop and SyntaxErrorCount become one record per file and family, emitted in `deps` JSON and as a `coverage` row kind in `deps -rows`. Existing fields stay. Proof: a closure test maps every existing unknown code to exactly one ground, goldens pin the output, and the rows schema accepts the new kind. {id: LP2-11, symbol: ProjectFileCoverage, package: pkg/lang/deps, reachable_from: cmdDeps, needs: LP2-10}
- [ ] LP2-12 Project infrastructure gaps into coverage. The HZ-3 read set, `UnknownReason` and the iac unknown class become one record per file and resource family, emitted by `resources` and `facts`. Proof: a closure test maps every unknown reason to exactly one ground, and goldens pin the output. {id: LP2-12, symbol: ProjectResourceCoverage, package: pkg/lang/iac, reachable_from: cmdResources, needs: LP2-10}
- [ ] LP2-4 Give every catalog key a value domain (closed set, integer range, span, digest or class) and an absence meaning (not present, not read or withheld). Absence meanings cite the coverage grounds of LP2-10 and define no parallel bar. `fathom-lang keys -check FILE` validates a stored facts output. Proof: the gate fails on any domain violation in the corpus outputs, and one seeded violation per domain kind is rejected. {id: LP2-4, symbol: ValidateFacts, package: pkg/lang/coverage, reachable_from: cmdKeys, needs: "LP2-3,LP2-10"}
- [ ] (op) LP2-13 Read coverage soundness on seeded deletion mutants (one dependency arc or resource fact removed from an input), checked against a native listing per family. Bar: zero false vouched, with the vouched share published per family. One false vouched demotes that family to unvouched until a new reading. {id: LP2-13, oracle: lexical, path: docs/bench/readings/library-platform/lp2-13-coverage.md, pattern: "^LP2-13 verdict: PASS$", needs: "LP2-11,LP2-12"}

### C2 Hostile-input read boundary

- [ ] (op) LP2-31 Read secret withholding on a seeded corpus of credential-shaped values, URL userinfo and high-entropy strings planted across ring-1 dialects, run through every JSON verb. Bar: zero leaked seeded secrets across all verbs and dialects, and no emitted digest equals SHA-256 of any seeded secret alone or of its key-and-value span (an offline-guess check). The test joins the gate and grows with each new JSON field and each new digest. {id: LP2-31, oracle: lexical, path: docs/bench/readings/library-platform/lp2-31-secrets.md, pattern: "^LP2-31 verdict: PASS$", needs: LP2-2}
- [ ] (op) LP2-32 Read the supervised child on a parser-bomb corpus: deep nesting, huge lines and YAML alias storms. Bar: every bomb ends Incomplete within the deadline and memory cap with no parent crash. A regression test runs in the gate. {id: LP2-32, oracle: lexical, path: docs/bench/readings/library-platform/lp2-32-bombs.md, pattern: "^LP2-32 verdict: PASS$", needs: LP2-2}
- [ ] (op) LP2-80 Read the parser-bomb corpus against a corrected bar. LP2-32 filed FAIL: its bar asked every bomb to end Incomplete, and three bombs ended as a skip with a named reason, which is as safe an answer. Bar, set here before the reading: every bomb ends Incomplete or skipped with a named reason, or reads complete with facts equal to those of the same file with its aliases written out, inside the deadline and the memory cap with no parent crash, and at least one bomb reaches the memory cap. The corpus keeps LP2-32's bombs and adds at least six it did not hold (deep YAML and JSON flow nesting, a wide alias fan-out below the expansion limit, a long template literal, deep Dockerfile continuation lines, deep HCL blocks, a Markdown list nested 5,000 deep). {id: LP2-80, oracle: lexical, path: docs/bench/readings/library-platform/lp2-80-bombs.md, pattern: "^LP2-80 verdict: PASS$", needs: LP2-32}
- [ ] LP2-81 No verb prints a local path the caller did not type. An open or read error names the file by its path under the root and the error's class, never the operating system's text. Found by the LP2-17 review in `window`, `outline` and `extract`. One helper turns an error into that form and every verb uses it. Proof: every verb of the dispatch table runs over a missing file, an unreadable file and a directory under a temporary root, and neither standard output nor standard error holds the root's absolute path. {id: LP2-81, symbol: PublicReadError, package: pkg/lang, reachable_from: cmdExtract, needs: LP2-17}
- [ ] LP2-33 Expose the supervisor as a library API (F100) in the new package `pkg/lang/supervise` (named so it does not shadow the standard library's `runtime`). It re-execs a supervisor entry point, either a one-line hook in the embedder's main or a `fathom-lang` binary pinned by digest, and returns the same Result with a typed Stop on a kill. If the hook is not installed and no pinned binary is given, it fails closed with a typed error and never reads in-process. `fathom-lang`'s `supervise.go` runs on it. The plain Reader still starts no process, and only binaries and embedders that choose the process boundary import `supervise`. Proof: the LP2-32 corpus through the library API meets the LP2-32 bar, killing the child mid-read yields Incomplete with a Stop and no panic in the parent, and a test without the hook gets the typed error and no in-process read. {id: LP2-33, symbol: NewSupervised, package: pkg/lang/supervise, reachable_from: cmdExtract, needs: LP2-32}
- [ ] LP2-34 Write the threat model as `docs/design/library-threat-model.md` with a `## Decision models` heading. It states what the reader guarantees on adversarial bytes (supervised limits, fail-closed redaction, no string or comment text) and what it does not (names can still carry text, and the in-process Reader is safe against slow input but not hostile input). Proof: the document cites the LP2-31 and LP2-32 readings and states the digest rule verbatim. {id: LP2-34, oracle: lexical, path: docs/design/library-threat-model.md, pattern: "^A digest is emitted only for a file, a tree or a span holding no withheld scalar[.]$", eq: 1, needs: "LP2-31,LP2-32"}

### C8 delivery: serve and the stdio MCP mode

- [ ] LP2-36 Add `fathom-lang serve`: JSON-RPC 2.0 over stdio. The method names are the verbs, starting with `at`, `find`, `outline`, `window` and `closure` over one root. The report builders of `at`, `find`, `outline` and `window` move from package main into `pkg/lang/view` first (the Go twin rule), each with its golden byte-equal. Every request names a tree digest (LP2-5). A session holds the base tree it opened, with no persistence. A `describe` method returns the tool table, from an embedded copy held equal to `examples/lang/agenttools/tools.json` by a test. Proof: answers are byte-equal to the one-shot verbs on the corpus, and a request naming an unknown digest is refused with a typed reason. {id: LP2-36, symbol: ServeStdio, package: pkg/lang/supervise, reachable_from: cmdServe, needs: "LP2-5,LP2-8,LP2-33"}
- [ ] LP2-38 Add an MCP mode of `serve`, stdio only, with its tool list generated from the same tool table. It lives only in `pkg/lang/supervise`, reaches no `internal/mcp`, `net/http` or socket, and no package the door imports holds it (I69 as amended by ADR-121). The product keeps the indexed, cross-repository MCP surface. Proof: MCP answers equal `serve` answers on the corpus, a test fails when the tool table and the MCP tool list differ, and the closure test shows no package the door imports reaches the MCP mode. {id: LP2-38, symbol: ServeMCP, package: pkg/lang/supervise, reachable_from: cmdServe, needs: LP2-36}

### C35 delivery: SARIF and graph rows

- [ ] LP2-23 Move the SARIF renderer from `internal/verify/sarif.go` into the new standard-library-only leaf `pkg/lang/export`. `internal/verify` keeps same-name wrappers (`renderSARIF`, `RenderSARIFRun`) that the product still calls, so `proof-credibility.md#PC-21` and `portable-receipts.md#EVX-2` stay anchored, and strict verify passes on both plans. `boundaries -sarif` and `review -sarif` emit SARIF 2.1.0, with coverage unknown as result kind "open" and the provenance header in run properties. `check -sarif` stays with `library-excellence.md#LX-3` and uses this writer. Proof: fathom's own gate SARIF is byte-equal before and after the move, the SARIF 2.1.0 schema validator passes on every new output, and GitHub code scanning accepts a sample. Reading: `lp2-23-sarif.md`. {id: LP2-23, symbol: WriteSARIF, package: pkg/lang/export, reachable_from: cmdBoundaries, certified_by: TestWriteSARIFPassesSchemaValidator, strength: conformance, needs: "LP2-6,LP2-10"}
- [ ] LP2-24 Add `closure -rows`: node, arc, stopper and coverage rows on the HLP-3 row contract. The cookbook gains recursive-CTE recipes for closure, reverse closure and paths. A recipe-kit test fails any negative recipe ("X is not reached") that does not join coverage rows. LX-49 keeps its own queries. Proof: recipe answers equal the `closure` verb's on the corpus on pinned SQLite and DuckDB, and a seeded negative recipe without the coverage join fails the kit test. {id: LP2-24, symbol: WriteGraphRows, package: pkg/depgraph/compose, reachable_from: cmdClosure, needs: "LP2-8,LP2-11"}

### C1 contract and wrappers

- [ ] LP2-52 Contract tiers and schema compatibility. Every embedded schema declares its tier (stable, provisional or experimental), and the catalog carries it. Every binary output uses one envelope (schema id, schema_version, tier, provenance header, coverage, payload). For outputs that exist today the envelope fields sit at the top level beside the current fields and nothing moves under `payload`. A Go package declares its tier in its package doc and its API snapshot, and an experimental Go package lives under an `x/` path. `fathom-lang schema -compat DIR` compares the embedded schemas with a copy (the last library tag's in the gate, a consumer's pinned copy outside it) and fails on a removed or retyped key or a shrunk closed set. The tag and the outside-module build stay `realignment.md#LIB-1` and `lang-library.md#LL-M7`. Proof: a seeded removed key, retyped key and removed enum member each fail the comparison. {id: LP2-52, symbol: CompareSchemas, package: pkg/lang/export, reachable_from: cmdSchema, needs: "LP2-6,LP2-23,realignment.md#LIB-1"}
- [ ] LP2-69 (split) C1 Distribution beyond Go. First part (W1): npm and Python packages that wrap the static binaries, assembled as tarballs and wheels by a Go release tool so the build, gate and CI run no Node, npm or pip, with TypeScript and Python types generated from the embedded schemas and golden-tested, and the stated gap that CI does not compile them with tsc. Publication uses the registry's HTTP API from the Go release tool, or a manual owner step outside CI, and the first publication is a release step the owner approves. Second part (W3): a WASI target whose weaker guarantee (no killable process unless the host provides one) is documented. Bar: wrappers install from their archives and run the goldens, generated types equal their committed copies, and the wasm build passes the golden tests byte-equal to native or files a no-go. {id: LP2-69, oracle: lexical, path: docs/bench/readings/library-platform/lp2-69-distribution.md, pattern: "^LP2-69 verdict: PASS$", needs: LP2-52}

## W2. Identity everywhere

### C19 Fingerprints for every ring-1 dialect

- [ ] LP2-22 Add a byte-tier fingerprint for every L3 or L4 code dialect whose span cell reads proven in `capabilities.json` and that has no structural tier: SHA-256 over the span bytes with line endings normalized and nothing else, labelled tier `byte` so no consumer mistakes it for a structural fingerprint. No byte fingerprint is emitted for a span the redactor withholds any scalar from, or for a non-code dialect (`FingerprintWithheld: "withheld-scalar"`). Structural fingerprints for C, C++, C#, Java, Rust and TypeScript stay `library-excellence.md#LX-54`, LX-54e and LX-54j. Proof: a single-token mutation inside a span changes its byte fingerprint at 1.000, LP2-31 finds no guessable digest, and the reading lists the dialects covered. {id: LP2-22, symbol: FingerprintBytes, package: pkg/lang, reachable_from: cmdExtract, certified_by: TestFingerprintBytesChangesOnSingleTokenMutation, strength: property, needs: "LP2-2,LP2-31"}

### C18 Stable symbol address

- [ ] LP2-19 Publish the symbol address `<path>#<qualified-name>[~<disambiguator>]` as a pure function in `pkg/lang`. `%` and `#` are escaped as `graph.go` escapes them today. The disambiguator is the signature fingerprint prefix first and the ordinal among equals second (two Go `init` functions in one file share the key `main.init`). Compose's `s:` node IDs use it. Addresses are location identities and are not stable across moves (LP2-45 bridges versions). Proof: on a mutation corpus addresses are unchanged across formatting-only and unrelated-symbol edits, inserting a duplicate in another file changes no address, and inserting one in the same file renumbers only symbols sharing its name and signature fingerprint. The reading publishes how often that happens on the corpus. {id: LP2-19, symbol: FormatSymbolAddress, package: pkg/lang, reachable_from: cmdClosure, needs: LP2-8}
- [ ] LP2-20 Publish the graph node-ID grammar (`f:`, `d:`, `s:`, `x:`, and the rollup's `KIND:KEY` unit ids, with `x:` becoming a purl where LP2-49 proves one) as a parser that `paths` uses for its targets. Proof: a round-trip property over every id in the closure goldens, and a seeded change to any prefix or escape rule fails it. {id: LP2-20, symbol: ParseNodeID, package: pkg/depgraph/compose, reachable_from: cmdPaths, needs: LP2-19}
- [ ] LP2-21 Add a `resolve` verb for Go, Python, TypeScript, Java and Rust. An address and an optional expected fingerprint go in. The current span comes out, or a typed refusal: not-found, ambiguous, stale (fingerprint differs) or unread. The precondition applies only where the dialect has a proven fingerprint. Proof: the LP2-19 mutation corpus resolves through the verb with zero wrong spans, stale preconditions are refused at 1.000, and on recorded real history every symbol in a formatting-only commit resolves to the same address. Reading: `lp2-21-resolve.md`. {id: LP2-21, symbol: ResolveAddress, package: pkg/lang/view, reachable_from: cmdResolve, certified_by: TestResolveAddressOnFormattingOnlyHistory, strength: conformance, needs: LP2-19}

### C4 Lossless segmentation

- [ ] LP2-17 Add a `segment` view for Go, Python, TypeScript and Markdown. It partitions a file into symbol, gap and header regions built on outline spans, names every gap region, and concatenates back to the file byte for byte. Output is positions only. Where a span is unknown the file reads partial and the region is a named gap, never a guess. Proof: a round-trip property over the corpus (concatenation equals input) at 1.000 for every admitted dialect, plus goldens. {id: LP2-17, symbol: SegmentFile, package: pkg/lang/view, reachable_from: cmdSegment, certified_by: TestSegmentRoundTripsCorpus, strength: property, needs: LP2-2}
- [ ] LP2-18 Add lexical-class spans (code, comment, string) from the existing grammars to `segment` output. Proof: class boundaries agree with `go/scanner`, Python `tokenize` and the TypeScript scanner on a stated sample at 1.000. Reading: `lp2-18-lexical-classes.md`. {id: LP2-18, symbol: ReadLexicalSpans, package: pkg/lang/view, reachable_from: cmdSegment, certified_by: TestLexicalSpansAgreeWithNativeScanners, strength: conformance, needs: LP2-17}

### C9 File and unit role facts

- [ ] LP2-14 Add a `roles` verb. Each file gets one closed role (generated, vendored, test, fixture, example, docs or source) with the id of the rule that decided it, extending the LX-44 fileclass rules for Go, Python, TypeScript and Java. Proof: zero wrong labels on at least 200 labelled files (50 per language), generated marking checked against linguist-style headers on the pinned corpus, and a rule id on every decision. {id: LP2-14, symbol: ClassifyFiles, package: pkg/lang/view, reachable_from: cmdRoles, certified_by: TestClassifyFilesAgreesWithLabelledFiles, strength: conformance, needs: LP2-2}
- [ ] (op) LP2-15 Read test-unit membership for Python and TypeScript in `roles`: the test unit each test file belongs to. Bar: agreement with `pytest --collect-only` and `jest --listTests` on the pinned corpus at 1.000 precision, recall published. {id: LP2-15, oracle: lexical, path: docs/bench/readings/library-platform/lp2-15-test-units.md, pattern: "^LP2-15 verdict: PASS$", needs: LP2-14}
- [ ] LP2-16 Add entry-point facts and fan-in ranks to `roles`. Entry points are Go mains, Python `__main__` guards and console-script declarations, Go handlers registered through the standard-library mux, and GitHub Actions workflow entry jobs. Fan-in rank per file comes from the composed graph, so the function lives in `pkg/depgraph/compose` (`view` cannot import `compose`, because `compose` imports `view`). Proof: zero wrong entries on at least 200 hand-labelled files (50 per language), Go mains agree with the main packages `go list` reports on the corpus, and fan-in equals a brute-force count over the graph. {id: LP2-16, symbol: FindEntryPoints, package: pkg/depgraph/compose, reachable_from: cmdRoles, certified_by: TestFindEntryPointsAgreesWithGoList, strength: conformance, needs: "LP2-14,LP2-8"}

### C20 Canonical package identity

- [ ] LP2-49 (split) C20 Canonical package identity: PackageRef and purl on graph nodes and external edges for Go, npm and Cargo from pins. Python is refused with its stated reason until its import-to-distribution map is measured. LP2-9's multi-root fixtures re-run with purls. Bar: the purl spec validator passes on every emitted ref, refs agree at 1.000 with the pinned identities `deps` reads (and with LP2-56's lockfile facts once landed), and no ref appears where the mapping is unmeasured. {id: LP2-49, oracle: lexical, path: docs/bench/readings/library-platform/lp2-49-package-identity.md, pattern: "^LP2-49 verdict: PASS$", needs: LP2-9}

### C21 Symbol lineage across trees

- [ ] LP2-45 (split) C21 Symbol lineage across trees: same, moved, renamed, split or unknown per symbol, exact by construction on equal fingerprints, so a move never reads as a delete plus an add. It is computed in `pkg/lang/view`, which needs no graph, and reported by `treedelta`. First slice: exact cross-file moves and same-body renames for Go and Python. Candidates stay `library-excellence.md#LX-5b`. Bar: zero false moved on a seeded refactor corpus, recall against hand-labelled real refactor commits published, and anything not exact reads unknown. {id: LP2-45, oracle: lexical, path: docs/bench/readings/library-platform/lp2-45-lineage.md, pattern: "^LP2-45 verdict: PASS$", needs: "LP2-19,LP2-22"}

### C29 harvest: Go test conservation

- [ ] LP2-77 Harvest the Go test-conservation core (removed tests, added skips, dropped assertions) of `internal/analysis/integrity` into `pkg/lang/view` and add a test-conservation section to `review`. Only the go/ast core moves. The package's `internal/connector`, `internal/projectdir` and `internal/techpack` uses stay behind, because the door's closure forbids them, and `internal/analysis/integrity` keeps same-name wrappers (`GuardedTests`, `Check`, `normalizedBodyHashOfDecl`, `GeneratedHandEdits`) that the product still calls, so `refactor-conservation.md` CV-7, CV-8, CV-9 and CV-11, `served-not-kept.md#PR-2` and `fathom-dir.md#FD-16` stay anchored and strict verify passes on those plans. Proof: zero disagreement with the internal detector on recorded fathom history, every labelled real test removal in the pinned history found, and the closure budget re-read. {id: LP2-77, symbol: ReadTestConservation, package: pkg/lang/view, reachable_from: cmdReview, certified_by: TestReadTestConservationFindsLabelledRemovals, strength: conformance, needs: LP2-2}

### C33 `cite`

- [ ] LP2-79 Create `pkg/lang/claim` with a `cite` verb for defines, encloses and imports. Each claim answers yes, no or unknown with a ground and coverage, and "no" only where the cited family is vouched (LP2-13). `claim` imports only `pkg/lang`, `pkg/lang/iac` and `pkg/lang/coverage` and takes arcs as caller data. The cookbook `verdict.rego` gains a pass branch that fires only when every cited family is vouched, so a clean tree no longer exits nonzero. Proof: zero yes on claims seeded false, zero no where coverage is unvouched, a clean fixture tree passes the policy, and the closure test holds `claim`'s import set. {id: LP2-79, symbol: CiteClaims, package: pkg/lang/claim, reachable_from: cmdCite, certified_by: TestCiteClaimsNeverAnswersNoUnderUnvouchedCoverage, strength: conformance, needs: "LP2-11,LP2-12,LP2-13,LP2-19"}

## W3. Reach, batch and history sources

### C26 Sound reachability products

- [ ] LP2-25 Add an `affected` verb. From a changed-file set it returns an exact core, reached only through arcs whose stoppers are all cannot-hide, and a stopper-widened superset, with the stoppers named, over the composed graph. Test files are marked by LP2-14 roles. Proof: unit tests on seeded graphs and the operator property test. LP2-26 holds the reading. {id: LP2-25, symbol: ComputeAffected, package: pkg/depgraph/compose, reachable_from: cmdAffected, needs: "LP2-8,LP2-11,LP2-13,LP2-14"}
- [ ] (op) LP2-26 Read `affected` on recorded history. Seed one fault per changed file on recorded history, run the full suite, and require every failing test to lie in the superset (zero misses), over at least 200 seeded faults across three subjects. The superset size is published, and recall of the core is checked against `go list -deps` and Nx where they exist. {id: LP2-26, oracle: lexical, path: docs/bench/readings/library-platform/lp2-26-affected.md, pattern: "^LP2-26 verdict: PASS$", needs: LP2-25}
- [ ] LP2-27 Make `paths` answer reachability in three values for file and package targets: yes with a shortest witness path, no only when every file on the reverse frontier is vouched (LP2-13), and unknown with the stoppers otherwise. Proof: zero "no" on seeded arcs hidden behind an unvouched file, and every witness path re-walks to a valid arc sequence. {id: LP2-27, symbol: FindReachWitness, package: pkg/depgraph/compose, reachable_from: cmdPaths, needs: "LP2-8,LP2-11,LP2-13"}
- [ ] LP2-28 Add a `stoppers` verb that groups unread or partial files by how many verdicts each blocks across a target set, ranked, with each group's ground code. Proof: leverage counts equal a brute-force recount on seeded graphs, and reading the top stopper on a fixture raises the complete share by its counted amount. {id: LP2-28, symbol: RankStoppers, package: pkg/depgraph/compose, reachable_from: cmdStoppers, needs: LP2-8}

### C14 Literal call-site arguments

- [ ] LP2-54 (split) C14 Literal call-site arguments from a pack-declared call table the caller can extend, through a generic call-table engine. First part: env-var reads in Go, Python, TypeScript and Java, classed literal key or computed key, with a span per site, plus one route-registration table. Then metric names, SQL table and topic names, script-binding registrations, feature-flag and translation-key reads, and a crypto table (crypto API calls, with algorithm and key-size literals as an allowlisted non-secret class under ADR-121 LV-D13). Values stay withheld except the key name the table declares. Bar: recall and precision against a hand-labelled corpus at a bar stated before the reading, zero computed keys reported as literal, and LP2-31 still passing. {id: LP2-54, oracle: lexical, path: docs/bench/readings/library-platform/lp2-54-call-args.md, pattern: "^LP2-54 verdict: PASS$", needs: "LP2-31,LP2-34"}

### C35 Interchange writers, rest of the first slice and later

- [ ] LP2-65 (split) C35 Interchange writers, the rest. First part: CycloneDX evidence fields (never a VEX status) on top of `library-excellence.md#LX-47`. Then VEX with evidence, in-toto statements for receipts and attestations, SCIP definitions and occurrences hand-encoded with no protobuf dependency (closure measured) and with level and coverage in document metadata, a frozen Rego and Conftest input contract over the LX-46 policy document, and CycloneDX CBOM components once LP2-54's crypto part lands. Each carries coverage and provenance. Bar: the CycloneDX, in-toto and SCIP validators pass on every output. {id: LP2-65, oracle: lexical, path: docs/bench/readings/library-platform/lp2-65-interchange.md, pattern: "^LP2-65 verdict: PASS$", needs: "LP2-23,library-excellence.md#LX-47"}

### C8 batch, overlays and the result cache

- [ ] LP2-37 Add batch input: `extract -archive` reads a tarball as an `fs.FS`, shards files across supervised children in stable path order, and writes resumable JSON Lines with header and footer rows (counts, digests) so a truncated stream is detectable. Multi-root runs key by root name. Proof: a killed shard resumes to byte-identical output, and a truncated stream fails footer validation. {id: LP2-37, symbol: OpenArchive, package: pkg/lang/supervise, reachable_from: cmdExtract, needs: "LP2-5,LP2-33"}
- [ ] LP2-78 Add overlays to `serve`. `overlay(base_digest, changes)` takes path-to-bytes changes, deletions or a unified diff, applies them in memory (refusing on context mismatch) and returns a new tree digest that later requests may name. Overlays are never written to disk and end with the session. An overlay is an immutable tree the caller names, not a synced editor document. Proof: on the corpus, every verb's answer over an overlay equals its answer after writing the overlay to a fresh directory and running the one-shot verb, and a diff with mismatched context is refused with a typed reason. {id: LP2-78, symbol: ApplyOverlay, package: pkg/lang/supervise, reachable_from: cmdServe, certified_by: TestOverlayAnswersEqualMaterializedTree, strength: property, needs: LP2-36}
- [ ] LP2-71 Add a content-addressed result cache under the caller's cache directory, keyed by the reader identity plus the content digest (I69). Proof: a cached read equals a cold read byte for byte on the corpus, changing any identity component misses the cache, and the no-dial-no-write test still sees writes only under the cache directory. {id: LP2-71, symbol: OpenResultCache, package: pkg/lang, reachable_from: cmdExtract, needs: LP2-6}
- [ ] (op) LP2-39 Baseline throughput: queries per second with a warm tree in `serve`, and files per minute in batch with a bomb mix. Both are frozen in the reading before either is advertised. {id: LP2-39, oracle: lexical, path: docs/bench/readings/library-platform/lp2-39-throughput.md, pattern: "^LP2-39 verdict: BASELINED$", needs: "LP2-36,LP2-37,LP2-71"}

### C37 Git tree source (added after scoring)

- [ ] LP2-73 Add `pkg/lang/gittree`: a pure-Go, read-only `fs.FS` over a repository's object store (loose objects and packfiles, zlib and delta decoding), standard library only, with limits on object size and delta depth. It verifies each git tree id against the bytes read, runs no git binary and makes no network call. The door never imports it. `extract -git DIR -rev REV` and `treedelta -git DIR A B` read through it, and a tree read this way carries its verified git tree id beside the tree digest. Proof: tree listings and blob bytes equal recorded `git ls-tree -r` and `git cat-file` output on pinned repositories, a corrupted or truncated object is refused and never read, and the closure test holds its standard-library-only import set. {id: LP2-73, symbol: OpenGitTree, package: pkg/lang/gittree, reachable_from: cmdExtract, certified_by: TestGitTreeMatchesRecordedGitOutput, strength: conformance, needs: LP2-5}

### C22 Cross-format link families

- [ ] LP2-46 (split) C22 Cross-format link families, each stating its unknowns. First slice: Dockerfile build-context links and image-name matching from build output to manifest reference. Then Terraform references and module sources after `library-excellence.md#LX-50`'s count, CloudFormation Ref and GetAtt (nested stacks are LX-30), Taskfile and Makefile includes, Helm values to templates, GitLab and other CI job inputs, test fixture and data files, and engine asset references. Bar: each family at 1.000 agreement with a native truth on the pinned corpus (the docker build context listing, `terraform graph` on fixture modules), with unresolved arcs read unknown and never dropped. {id: LP2-46, oracle: lexical, path: docs/bench/readings/library-platform/lp2-46-link-families.md, pattern: "^LP2-46 verdict: PASS$", needs: LP2-8}

### C25 Occurrences and binding candidates

- [ ] LP2-47 (split) C25 Occurrences beyond Go and a prose resolver: exact-spelling identifier occurrences with authored ranges for Python, TypeScript and Java under LX-55a's bars, path occurrences in config and docs, and a resolver from doc and prose mentions to symbol addresses, always labelled candidate. Binding candidates and their per-strategy precision stay `library-excellence.md#LX-55`. Bar: precision 0.95 for non-candidate output and recall published, against scip-python and scip-typescript per strategy, and a strategy below its bar ships candidate-only. {id: LP2-47, oracle: lexical, path: docs/bench/readings/library-platform/lp2-47-occurrences.md, pattern: "^LP2-47 verdict: PASS$", needs: "LP2-18,LP2-19"}

C1's wasm part is LP2-69's second part (W1 section).

## W4. Change and claims

### C27 Universal structural delta

- [ ] LP2-29 Add JavaScript symbol delta on the proven LX-54f fingerprints: added, removed and changed per symbol through `delta` and `treedelta`. Every unaccounted byte lands in a named residue built from LP2-17 gap regions. TypeScript joins when LX-54e passes and Java when LX-54 passes, each as a row split from this one. Proof: a native development replay in both directions with zero disagreements, then an independent holdout. A round-trip property holds on the corpus: applying the reported changes to the before-spans reproduces the after-file, with zero silent bytes. Reading: `lp2-29-javascript-delta.md`. {id: LP2-29, symbol: deltaReadJavaScriptOccurrence, package: pkg/lang/view, reachable_from: cmdDelta, needs: LP2-17}
- [ ] LP2-30 Diff two composed graphs: added and removed nodes and arcs, with coverage as the meet of both sides, through `treedelta -graph`. Proof: a graph diffed with itself is empty, applying the diff to the before-graph yields the after-graph on seeded pairs, and a family reads vouched only when both trees are. {id: LP2-30, symbol: DiffGraphs, package: pkg/depgraph/compose, reachable_from: cmdTreeDelta, needs: "LP2-8,LP2-11"}
- [ ] LP2-44 Create `pkg/lang/change` for operators that need both `view` and `compose` (graph-aware review, hazard classes, receipts, alignment, mutants, history walk, context packs, estate documents). `delta`, `treedelta` and `review` stay in `pkg/lang/view`: moving them would need forwarders in `view` that import `change`, which imports `compose`, which imports `view`. Its first function, `ReviewTrees`, returns `view`'s review of two trees joined with the composed-graph diff (LP2-30), and `review -graph` calls it. Proof: the change package has an API snapshot, `review` goldens without `-graph` are byte-equal, and the closure budget is re-read. {id: LP2-44, symbol: ReviewTrees, package: pkg/lang/change, reachable_from: cmdReview, needs: "LP2-8,LP2-30"}
- [ ] LP2-72 (split) C27 Fact-family delta: added, removed and changed facts per catalog key template (LP2-3) between two trees through `treedelta -facts`, first for the IDL surface (LP2-41) and policy match (LP2-43) families, each with coverage as the meet of both sides. Bar: applying the delta to the before-facts yields the after-facts on seeded pairs and on recorded real history, and the delta is empty on formatting-only mutants. {id: LP2-72, oracle: lexical, path: docs/bench/readings/library-platform/lp2-72-fact-delta.md, pattern: "^LP2-72 verdict: PASS$", needs: "LP2-4,LP2-41,LP2-43"}

### C15 API surface facts

- [ ] LP2-40 Add a visibility field to symbols for Go (identifier case), Python (`__all__` and the underscore convention, unknown where `__all__` is computed), TypeScript (export modifiers and export lists) and Java (modifiers). Proof: exported sets agree with `go doc`, the `__all__` convention and tsc declaration emit on the corpus, and Java agrees with at least 200 hand-labelled files (50 per language across the four). Reading: `lp2-40-visibility.md`. {id: LP2-40, symbol: ReadVisibility, package: pkg/lang, reachable_from: cmdExtract, certified_by: TestReadVisibilityAgreesWithNativeListings, strength: conformance, needs: LP2-2}
- [ ] (op) LP2-41 Declare a closed IDL surface family for protobuf and OpenAPI in their packs: types, fields, operations and required-ness. Bar: the surface agrees with buf and oasdiff surface listings at 1.000 agreement on the pinned corpus. {id: LP2-41, oracle: lexical, path: docs/bench/readings/library-platform/lp2-41-idl-surface.md, pattern: "^LP2-41 verdict: PASS$", needs: LP2-3}

### C17 Policy-match and waiver facts

- [ ] LP2-42 Read inline suppressions as a closed fact family: tool, rule id, span, reason present or absent, and expiry where written. It covers Go (`nolint`), Python (`type: ignore`, `noqa`), TypeScript (`eslint-disable`, `ts-ignore`, `ts-expect-error`) and Terraform (`checkov:skip`, `tfsec:ignore`, `trivy:ignore`), read only inside LP2-18 comment spans. The reason text is withheld. Proof: recall against grep truth for literal markers at 1.000 on the corpus, and zero markers inside strings reported. {id: LP2-42, symbol: ReadSuppressions, package: pkg/lang/view, reachable_from: cmdFacts, certified_by: TestReadSuppressionsRecallAgainstGrep, strength: conformance, needs: LP2-18}
- [ ] (op) LP2-43 Declare match-target facts for Kyverno and Gatekeeper in their packs: the kinds, resource types and fields each policy matches, with a computed-match unknown. Bar: match targets agree with each engine's own resolution at 1.000 agreement on the pinned corpus. {id: LP2-43, oracle: lexical, path: docs/bench/readings/library-platform/lp2-43-policy-match.md, pattern: "^LP2-43 verdict: PASS$", needs: LP2-3}

### C13 Provider catalog intelligence

- [ ] LP2-35 Add `catalog diff A B` over two imported versions of one provider, per attribute: added, removed, newly required, newly deprecated, sensitivity changed, replacement (ForceNew) changed, and unknown where neither catalog carries a replacement source. Lockfile binding stays `change-hazards.md#HZ-4b` and replacement facts stay `iac-facts.md#IF-13`. Proof: agreement with the provider schema JSON diff at 1.000 on pinned provider pairs, and attributes with no replacement source read unknown, never in place. Reading: `lp2-35-catalog-diff.md`. {id: LP2-35, symbol: DiffCatalog, package: pkg/lang/iac, reachable_from: cmdCatalog, certified_by: TestDiffCatalogAgreesWithSchemaDiff, strength: conformance, needs: LP2-2}

### C31 Typed mutant generator

- [ ] LP2-61 (split) C31 Typed mutant generator in `pkg/lang/change`: span-exact mutations of the caller's bytes driven by fact families and the catalog (weaken a pin, drop runAsNonRoot, widen a permission, literalize a secret reference, delete an assertion, rename a key on one side, mask a body), each with its expected fact delta. First slice: the pin, permission, sensitive-slot and test-assertion families. Check-derived operators stay `change-hazards.md#HZ-16`. Bar: re-reading each mutant shows exactly the expected fact delta at 1.000. The mutants seed the LP2-13, LP2-50 and LP2-59 readings and never replace their outside oracle. {id: LP2-61, oracle: lexical, path: docs/bench/readings/library-platform/lp2-61-mutants.md, pattern: "^LP2-61 verdict: PASS$", needs: "LP2-4,LP2-44"}

### C29 Change hazard classes

- [ ] LP2-50 (split) C29 Change hazard classes over a delta, in `pkg/lang/change`, with a public hazard Go API (LREG-17). After LP2-77's Go harvest: Python and TypeScript test conservation, then pin, permission, value-class and IAM widening, added suppressions (LP2-42), replacement forecasts from catalog facts (LP2-35) and a semver candidate class from the API surface (LP2-40). Terraform H-checks stay `change-hazards.md` (HZ-10) and the hazard entry stays LIB-7. Bar: 100 percent kill per class on seeded hazard mutants paired with held-out real hazards from history, zero hazards on formatting-only mutants, and semver classes in agreement with apidiff and cargo-semver-checks on their overlap. {id: LP2-50, oracle: lexical, path: docs/bench/readings/library-platform/lp2-50-hazard-classes.md, pattern: "^LP2-50 verdict: PASS$", needs: "LP2-14,LP2-35,LP2-40,LP2-42,LP2-44,LP2-77"}

### C30 Edit receipt and precondition

- [ ] LP2-53 (split) C30 Edit receipt and precondition, in `pkg/lang/change`. A `receipt` verb over two trees with a declared address list, for Go, Python and TypeScript, attributes every changed byte to a declared symbol, an undeclared symbol or a named gap region, with complete or partial status. `receipt` and `review` also accept a base tree and a unified diff. Bar: attributed bytes sum to the changed bytes on the corpus and on recorded real commits, and stale preconditions are always refused under concurrent-edit replay. {id: LP2-53, oracle: lexical, path: docs/bench/readings/library-platform/lp2-53-receipt.md, pattern: "^LP2-53 verdict: PASS$", needs: "LP2-17,LP2-21,LP2-44"}

### C33 Three-valued claim checker

- [ ] LP2-51 (split) C33 Three-valued claim checker in `pkg/lang/claim`, after LP2-79's `cite`. Closed claims (exists, defines, encloses, references, imports, depends-on, reaches, no_path, layer, acyclic, in-scope, unchanged) each answer yes, no or unknown with a ground and coverage. Claims compose only through all, any, not and forall over a named set, as data, with no variables and no recursion. A claim that a requirement, control or policy is met is a verdict and is refused. First slice: `cite` for references, and boundaries v2 with transitive no_path and witness paths over caller-supplied arcs. The kernel is `change-hazards.md#HZ-14`, in `pkg/lang/claim` per LP2-2, and returns holds, violated or unknown per caller-supplied check. Bar: zero yes on claims seeded false, zero no where coverage is unvouched, and the unknown share published per claim kind. {id: LP2-51, oracle: lexical, path: docs/bench/readings/library-platform/lp2-51-claims.md, pattern: "^LP2-51 verdict: PASS$", needs: "LP2-10,LP2-13,LP2-19,LP2-27,LP2-79,change-hazards.md#HZ-14"}

### C32 History walk and property-flip search

- [ ] LP2-63 (split) C32 History walk and fact bisect, in `pkg/lang/change`: a `bisect` verb over an ordered list of tree snapshots, or a commit range read through LP2-73, with content-addressed reuse (LP2-71). It finds the first snapshot where a typed fact predicate flips, starting with pin class and symbol-exported predicates, and reads unknown at any unreadable step. Bar: the flip snapshot found exactly on seeded histories and on recorded real pin changes, an unreadable step yielding unknown and never a skip, and the re-reading cost published as a cache hit rate. {id: LP2-63, oracle: lexical, path: docs/bench/readings/library-platform/lp2-63-bisect.md, pattern: "^LP2-63 verdict: PASS$", needs: "LP2-6,LP2-44,LP2-71,LP2-73"}

## W5. Fact families and joins

- [ ] LP2-48 (split) C12 Infrastructure value facts. First slice: value-free sensitive-slot classes (literal, secret reference, defaulted, expression) for Compose, Actions and Helm values, and Kubernetes and Helm sizing facts (requests and limits, replicas, autoscaler bounds) with literal-only Helm defaults. Then Terraform, CloudFormation and Kubernetes slots beyond LX-25c, data-store declarations, and IAM statement facts (action, resource and condition sets) from JSON, CloudFormation, Terraform and `jsonencode` forms. Bar: literal class at 1.000 and defaulted at 0.99 against hand-labelled slots, zero values on the LP2-31 corpus, and the IAM parse checked against Access Analyzer policy grammar cases. {id: LP2-48, oracle: lexical, path: docs/bench/readings/library-platform/lp2-48-value-facts.md, pattern: "^LP2-48 verdict: PASS$", needs: LP2-31}
- [ ] LP2-55 (split) C11 Supply-chain and build-input facts, extending LX-26. First slice: GitHub Actions and GitLab CI triggers and input trust, untrusted-expression sites that reach shells, token permissions and checkout credentials, plus Dockerfile `ADD` URL and `RUN curl` fetches with pin class and integrity attribute. Then Bazel `http_archive`, Nix `fetchurl`, package installs in steps, and install hooks (`package.json` scripts, `setup.py`). Bar: recall on a seeded corpus of known-bad workflows, with zizmor and Scorecard findings as the oracle, at a bar stated before the reading, zero false "pinned with integrity", and unreadable expressions read unknown. {id: LP2-55, oracle: lexical, path: docs/bench/readings/library-platform/lp2-55-supply-chain.md, pattern: "^LP2-55 verdict: PASS$", needs: LP2-3}
- [ ] LP2-56 (split) C16 Lockfile and licence facts after `library-excellence.md#LX-48`'s census: npm and Cargo lockfile package facts with line spans and dev, test and prod scope, the file-to-package join, then licence and SPDX fields from `package.json`, `Cargo.toml` and file headers. No resolver (ADR-114). Bar: package sets agree with `npm ls` and `cargo metadata` on every pinned-corpus file, and one disagreement keeps that ecosystem facts-only. {id: LP2-56, oracle: lexical, path: docs/bench/readings/library-platform/lp2-56-lockfiles.md, pattern: "^LP2-56 verdict: PASS$", needs: library-excellence.md#LX-48}
- [ ] LP2-57 (split) C10 Path-pattern engine: one library function that matches paths under each system's own semantics (CODEOWNERS last match wins, `.gitignore` and `.dockerignore`, GitHub Actions paths, GitLab `rules:changes`, Taskfile sources, Bazel-style globs). First slice: extract the Actions matcher from `pathfilters` and the ignore handling from `dockerfile_context.go` into the engine, and add a CODEOWNERS dialect read into pattern facts with spans. Bar: zero disagreements with `git check-ignore`, the docker build context listing and the GitHub CODEOWNERS spec cases on a generated pattern corpus. {id: LP2-57, oracle: lexical, path: docs/bench/readings/library-platform/lp2-57-path-patterns.md, pattern: "^LP2-57 verdict: PASS$", needs: LP2-2}
- [ ] LP2-59 (split) C24 Cross-family key joins. Writer facts join reader facts on a shared key (env var, ConfigMap key, metric name, table or topic name, image name, runbook URL), emitted as candidates with a named strategy (literal key equality) under ADR-118 LX-D5. Each key reads matched, written-not-read, read-not-written, or unknown where either side is computed or uncovered. First slice: env vars from Go, Python and TypeScript readers to Kubernetes, kustomize and Compose writers. Bar: seeded rename mutants detected at 1.000, "read nowhere" stated only when every reader dialect for the key is vouched (LP2-13) and phrased as unmatched-under-strategy, and precision checked on a hand-labelled service corpus. {id: LP2-59, oracle: lexical, path: docs/bench/readings/library-platform/lp2-59-key-joins.md, pattern: "^LP2-59 verdict: PASS$", needs: "LP2-13,LP2-54"}
- [ ] LP2-58 (split) C34 Budgeted context pack, in `pkg/lang/change`. From an anchor (stack trace, failing test, diff hunk) it plans spans under a stated byte or line budget: enclosing symbols, doc windows, closure out to depth N and skeletons, in a deterministic ranking. The output lists what was omitted with sizes and where the closure stopped. Positions only. First slice: a `pack` verb for diff anchors over Go, Python and TypeScript. Bar: byte-equal plans across reruns, and on a seeded-task corpus PASS when the pack's needed-definition share is at least an aider-style repository map's at equal budget. {id: LP2-58, oracle: lexical, path: docs/bench/readings/library-platform/lp2-58-pack.md, pattern: "^LP2-58 verdict: PASS$", needs: "LP2-8,LP2-19,LP2-44"}
- [ ] LP2-74 (split) C38 Command entry points (added after scoring): build, test, lint and run commands as closed facts from makefile, taskfile, `package.json` scripts, GitHub Actions and GitLab CI run steps, Dockerfile RUN and tiltfile. Each command is a span plus its target, task or script name, never its text, with its working directory, the declared inputs it touches and the families that could not be read. A justfile dialect enters only by measured admission. It may start once LP2-14 lands. Bar: commands agree with each tool's own listing (`make -pn`, `task --list-all`, the `package.json` scripts keys) at 1.000 on the pinned corpus, unreadable steps read unknown, and LP2-31 still passing. {id: LP2-74, oracle: lexical, path: docs/bench/readings/library-platform/lp2-74-commands.md, pattern: "^LP2-74 verdict: PASS$", needs: "LP2-3,LP2-14"}
- [ ] LP2-75 (split) C39 Agent configuration surface (added after scoring): instruction files (AGENTS.md and similar instruction markdown, editor rule files), MCP server registration files, devcontainer definitions and git hook configs (`git-hooks-config` is L1). Closed classes: commands that run automatically on open, referenced paths that exist or are missing, network-capable tool registrations, and instruction regions as spans only (law L2). New dialects enter only by measured admission. Bar: each class agrees with a hand-labelled corpus at a bar stated before the reading, and zero text from instruction regions on the LP2-31 corpus. {id: LP2-75, oracle: lexical, path: docs/bench/readings/library-platform/lp2-75-agent-config.md, pattern: "^LP2-75 verdict: PASS$", needs: "LP2-3,LP2-18"}

## W6. Composition

- [ ] LP2-62 (split) C36 Composed estate documents in `pkg/lang/change`, built only from other views, catalog-neutral. First slice: a `dossier` from facts, sbom, inventory, check, cycles and resources, with refusals listed and a provenance header. Then entities (components, APIs, resources, systems) with per-entity coverage, and task manifests for masked-body tasks. Bar: byte-equal regeneration from the same archive digest, coverage on every section, and no entity without its source spans. {id: LP2-62, oracle: lexical, path: docs/bench/readings/library-platform/lp2-62-dossier.md, pattern: "^LP2-62 verdict: PASS$", needs: "LP2-6,LP2-8,LP2-10,LP2-44"}
- [ ] LP2-64 (split) C28 Three-way alignment and splice, in `pkg/lang/change`: align base, ours and theirs by address, decide formatting-only sides by fingerprint, splice non-overlapping symbol changes byte-exactly while preserving inter-symbol regions, and refuse otherwise with a one-line reason. It returns bytes and writes nothing. First slice: Go and Python with a refusal taxonomy and a git merge-driver example. Bar: on replayed merge history, zero merges that differ from the recorded human resolution among the cases it chose to resolve, with the refusal share published. {id: LP2-64, oracle: lexical, path: docs/bench/readings/library-platform/lp2-64-splice.md, pattern: "^LP2-64 verdict: PASS$", needs: "LP2-17,LP2-19,LP2-44"}

## Depth track

- [ ] LP2-60 (split) C3 Dialect depth and admission. First slice: name the stoppers behind the Go reverse-closure reading and close the largest class. Then a measured verdict for unity-asmdef, then text-serialized engine assets (Unity scene, prefab and meta, Godot scene and GDScript) and shader include edges, each only through measured admission. Coverage-debt rows stay where they are: `library-excellence.md` LX-13 to LX-16, LX-40e, LX-61 and LX-62. Bar: each split part states a numeric complete-share target per ecosystem before dispatch (for the first part, the Go reverse-closure complete share against the 0/84 census), with recall and precision against `go list`, pip and tsc listings, and a dialect level changes only with a filed reading. {id: LP2-60, oracle: lexical, path: docs/bench/readings/library-platform/lp2-60-depth.md, pattern: "^LP2-60 verdict: PASS$", needs: LP2-28}

## Remaining slices of earlier capabilities

- [ ] LP2-66 (split) C26 Reachability, the rest: a minimal needed file set beyond Go that generalizes `needs`, and partitions of targets by closure overlap with a named residue. Bar: a needed set misses no file the native build reads on fixture subjects, and every target lands in exactly one partition or the residue. {id: LP2-66, oracle: lexical, path: docs/bench/readings/library-platform/lp2-66-reach-rest.md, pattern: "^LP2-66 verdict: PASS$", needs: LP2-25}
- [ ] LP2-67 (split) C15 API surface, the rest: structural signatures (parameters added, removed or retyped), surface families for GraphQL, JSON Schema, Prisma and SQL DDL, and IaC module variables and outputs and Helm chart values as a module interface. Bar: each family against its native surface tool on a pinned corpus, at a bar stated before its reading. {id: LP2-67, oracle: lexical, path: docs/bench/readings/library-platform/lp2-67-surface-rest.md, pattern: "^LP2-67 verdict: PASS$", needs: "LP2-40,LP2-41"}
- [ ] LP2-68 (split) C17 Policy match, the rest: match targets for Rego, Checkov custom checks, Cloud Custodian and Azure Policy, with computed matches read unknown. Bar: agreement with each engine's own resolution at 1.000 agreement on the pinned corpus. {id: LP2-68, oracle: lexical, path: docs/bench/readings/library-platform/lp2-68-policy-rest.md, pattern: "^LP2-68 verdict: PASS$", needs: LP2-43}

## Standing rows

- [ ] (op) LP2-70 Keep-or-cut reading at each library tag: per surface, its latest reading against its bar and the releases since it last passed, plus the scoreboard of `docs/design/library-vision.md` section 3.4. Use counts come from public importer listings (the Go module index's importers page, GitHub dependents), are recorded and never decide. A surface below its bar for two releases, or with a maintenance cost recorded in a decision, is cut in the next release with a change note. The first reading runs at the first library tag after W1. {id: LP2-70, oracle: lexical, path: docs/bench/readings/library-platform/lp2-70-keep-or-cut.md, pattern: "^LP2-70 verdict: (KEEP|CUT)", needs: "LP2-2,realignment.md#LIB-1"}
- [ ] LP2-76 Add the readiness-probe harness. A probe is a gate-executed recipe under `examples/usecases/<S-id>/`, at most about 150 lines, that imports only public surfaces (the Go module, the verbs, `serve` or the MCP mode), runs on a committed fixture tree, and asserts both the positive answer and the coverage-bounded negative answer. The harness runs every probe and generates the atlas Ready column of `docs/design/library-vision.md`. Proof: the first probe written passes, a seeded removal of a public symbol a probe imports fails it, and a hand edit to the generated column fails the gate. {id: LP2-76, symbol: CollectProbeResults, package: examples/usecases, reachable_from: TestReadinessProbes, needs: LP2-1}

## Risks

| Id | Risk | Control |
|---|---|---|
| R1 | Coverage turns into a second capability matrix. | Coverage grounds cite the matrix and define no parallel bar (LP2-4, LP2-10). |
| R2 | Each new package spends closure budget, and the identity layer has no headroom. | Identity stays pure functions in `pkg/lang` with no new import. Each package row re-reads the budget and joins the closure test with its own allowed set. |
| R3 | Capability built without consumers becomes well-measured surface nobody calls. | LP2-70 applies the two-release cut. LP2-76's probes show what can be built. |
| R4 | Promoting a surface to stable on readings alone freezes a design no outside caller has tested. | Surfaces enter provisional or experimental (LP2-52), and stable needs two releases without a break. |
| R5 | Moves out of package main and `internal/` break claimed rows in other plans. | The Move rule: re-anchor or keep same-name wrappers in the same landing, with strict verify on each touched plan. |
| R6 | Gate time grows with every oracle corpus. | Per-capability gate-time budget at admission, recorded oracle outputs, and the cut counts gate cost (library vision LV-R16). |

## Appendix: use cases

Each use case is complete at the wave where every capability it needs has landed its scored first slice. "Complete at rank" is where it would complete under strict ranked order. Rows are sorted by wave, then rank. Needs are direct needs, in rank order.

| Id | Use case | Value | Needs | Complete at rank | Ready at |
|---|---|---|---|---|---|
| S55 | Structural chunker and incremental re-embedder for code RAG | 4 | C4, C18, C19, C35 | 9 | W3 |
| S14 | Process analytics over agent trajectories | 3 | C7, C9, C18, C26, C8 | 14 | W3 |
| S17 | Source-to-workload map: what does this commit deploy | 5 | C23, C6, C26, C22 | 18 | W3 |
| S38 | Zero-config structure layer for editors in config and build dialects | 3 | C4, C8, C22, C1 | 24 | W3 |
| S53 | Serverless, client-side code intelligence | 3 | C4, C2, C1 | 24 | W3 |
| S7 | Symbol-level corpus dedup, decontamination and quality filtering | 4 | C9, C19, C35, C2, C8, C3 | 32 | W3 plus depth track |
| S46 | Game asset and script dependency map | 4 | C23, C26, C22, C3 | 32 | W3 plus depth track |
| S54 | Negative-answer oracle for coding agents | 5 | C6, C26, C8, C25, C3 | 32 | W3 plus depth track |
| S32 | Documentation and spec drift anchors | 4 | C4, C18, C19, C27, C25 | 19 | W4 |
| S51 | Interface estate: one breaking-change model across IDLs | 4 | C9, C27, C15, C25 | 19 | W4 |
| S29 | Cross-language semver gate with real-usage evidence | 4 | C19, C27, C8, C15, C21, C25, C20 | 21 | W4 |
| S30 | Evidence layer for AI PR reviewers and PR shape classification | 5 | C6, C35, C26, C27, C21, C29 | 22 | W4 |
| S2 | Hermetic structural reward and reward-hack detector | 5 | C7, C6, C19, C27, C8, C17, C29, C33 | 23 | W4 |
| S9 | Edit warrants: structural permission layer for agents | 5 | C6, C9, C27, C21, C29, C33 | 23 | W4 |
| S11 | Grounded citation checking for answers about code | 3 | C6, C18, C25, C33 | 23 | W4 |
| S34 | Polyglot architecture fitness with a living map | 4 | C23, C35, C26, C27, C33 | 23 | W4 |
| S5 | Symbol-addressed editing with compare-and-swap | 5 | C4, C18, C19, C30 | 25 | W4 |
| S37 | Rename, move and migration conservation verifier | 4 | C21, C22, C25, C33, C30 | 25 | W4 |
| S56 | Replayable edit receipts as supply-chain attestations | 4 | C7, C35, C1, C30 | 25 | W4 |
| S47 | Modding and scripting API compatibility ledger | 3 | C19, C27, C8, C15, C25, C14 | 26 | W4 |
| S21 | Typed incident diff between release artifacts | 4 | C27, C8, C29, C3 | 32 | W4 plus depth track |
| S13 | Trust-graded datasets for evals and empirical research | 4 | C5, C7, C6, C35, C8, C3, C31 | 33 | W4 plus depth track |
| S48 | Structural teaching and polyglot autograding | 3 | C26, C2, C15, C21, C33, C31 | 33 | W4 |
| S25 | Fleet deprecation census and migration estimator | 4 | C6, C35, C13, C8, C25, C32 | 35 | W4 |
| S36 | Symbol-stable history, ownership and churn | 3 | C7, C19, C21, C32 | 35 | W4 |
| S50 | Structural archaeology: bisect on facts | 4 | C26, C27, C32 | 35 | W4 |
| S19 | Value-free sensitive-slot audit | 4 | C35, C2, C13, C12 | 20 | W5 |
| S35 | Plan-free provider upgrade and migration assistant | 4 | C35, C27, C13, C12 | 20 | W5 |
| S43 | Pre-plan cost and capacity read | 4 | C27, C13, C12 | 20 | W5 |
| S15 | Credential-free IaC change forecast for any PR, forks included | 5 | C6, C35, C27, C13, C22, C12, C29 | 22 | W5 |
| S24 | IAM privilege-widening gate | 4 | C27, C12, C29 | 22 | W5 |
| S4 | Guardrail for agent-edited infrastructure | 5 | C35, C27, C13, C12, C29, C33, C30, C11 | 27 | W5 |
| S18 | Re-derivable compliance ledger and signed property attestations | 5 | C5, C7, C6, C35, C12, C1, C11 | 27 | W5 |
| S22 | Build hermeticity and remote-fetch integrity audit | 4 | C35, C29, C11 | 27 | W5 |
| S52 | Polyglot CI/CD trust-boundary map and posture | 4 | C35, C26, C22, C11 | 27 | W5 |
| S1 | Offline hallucination and slopsquat gate for agent patches | 5 | C6, C27, C13, C25, C20, C33, C16 | 28 | W5 |
| S23 | Source-evidenced SBOM with reachability and VEX | 4 | C7, C6, C35, C26, C20, C16 | 28 | W5 |
| S27 | Execution-free trust index and upload triage for registries | 4 | C7, C2, C8, C1, C11, C16 | 28 | W5 |
| S41 | Licence obligation reachability | 4 | C9, C26, C20, C16 | 28 | W5 |
| S10 | Safe-skip polyglot test selection | 4 | C23, C6, C9, C26, C22, C10 | 29 | W5 |
| S31 | Proven CI trigger filters: correctness linter and spend reduction | 4 | C35, C26, C22, C10 | 29 | W5 |
| S33 | Minimal-context extraction: splits, vendoring, sandboxes, build contexts | 3 | C23, C26, C22, C20, C10 | 29 | W5 |
| S42 | Ownership graph and orphan risk | 4 | C23, C26, C10 | 29 | W5 |
| S3 | Secret-safe, injection-hardened navigation of untrusted repositories | 5 | C4, C18, C2, C8, C1, C34 | 30 | W5 |
| S6 | Budgeted, gap-stating context packing | 4 | C6, C26, C25, C34 | 30 | W5 |
| S44 | Onboarding first-week map | 4 | C23, C9, C18, C26, C34 | 30 | W5 |
| S16 | Config key contract between code and deployment | 5 | C6, C12, C14, C24 | 31 | W5 |
| S20 | Policy coverage map | 4 | C5, C35, C17, C12, C24 | 31 | W5 |
| S45 | Static data lineage and privacy data map | 4 | C6, C12, C20, C14, C24 | 31 | W5 |
| S49 | Observability coverage map | 4 | C6, C22, C14, C24 | 31 | W5 |
| S26 | Mutation testing for policy-as-code | 3 | C17, C12, C31 | 33 | W5 |
| S8 | Generating solvable, self-contained coding tasks | 4 | C18, C19, C26, C25, C31, C36 | 34 | W6 |
| S39 | Self-assembling service catalog | 5 | C23, C6, C15, C22, C36 | 34 | W6 |
| S40 | Clean-room due diligence and escrow x-ray | 5 | C7, C6, C35, C2, C20, C16, C36 | 34 | W6 |
| S12 | Multi-agent work partitioning and conflict prediction | 3 | C26, C27, C21, C28 | 36 | W6 |
| S28 | Formatting-aware semantic merge driver | 4 | C4, C19, C2, C28 | 36 | W6 |
