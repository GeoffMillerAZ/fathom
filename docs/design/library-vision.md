# The standalone library: vision and roadmap

Status: accepted direction, 2026-12-23 (architect, under the owner's delegation of design decisions). Lands as `docs/design/library-vision.md`. It supersedes the ordering and the held list of the first uplift plan (`UP-n` candidates), and builds on ADR-092, ADR-112, ADR-114, ADR-115, ADR-116, ADR-118 and ADR-119, `docs/design/library-roadmap.md` and `docs/design/library-excellence.md`. Capability ids `C1` to `C36` and use-case ids `S1` to `S56` are defined in `docs/design/library-vision-data.json`, which lands with this document. Priority, rank, reach and the Ready-at waves of sections 1, 5 and 7 recompute from it (priority is reach divided by effort plus risk). Capabilities `C37` to `C39` and use cases `LV-X1` to `LV-X25` were added after scoring and carry no score. The plan `docs/plans/library-platform.md` follows the waves W0 to W6 of this document, one plan section per wave. The decision is ADR-121. Ids minted here use the `LV-` prefix.

## 1. Verdict

The library already does the hard part. It reads 121 dialects offline, each with a measured level, and needs no build, toolchain, network, credentials, git or daemon. Its answers say where they stop. We know of no incumbent that offers that last property. That is a hypothesis under ADR-112 decision 7, not yet checked against pinned primary evidence, and it is what lets a tool act on a negative answer: skip this test, delete this function, call this bill of materials complete, approve this agent edit.

Four things hold it back, and none of them is parsing:

1. It cannot be installed by version. The newest release predates the library.
2. Gaps travel in at least nine shapes, with no single record that says "absence may be stated here".
3. Symbol, package and tree identity stop at a few languages, so facts from different files, versions and repositories cannot join exactly.
4. The graph composer, rollup, review output, SBOM and SQL kit live in the CLI's `package main`, so a Go embedder gets less than the binary.

The roadmap fixes those in dependency order, delivers every existing verb to every kind of caller in W1, then builds the change, claim and fact-family layers that six worlds of tools need. Capability is built ahead of named consumers, because a consumer cannot build on a capability that does not exist. Engineering honesty is unchanged: every capability lands with a measured reading, a wired first use and its coverage stated.

| Wave | Theme | Capabilities, in build order | Use cases fully enabled | Cumulative |
|---|---|---|---|---|
| W0 | Release what exists | C1 (tag) | 0 | 0 |
| W1 | Trust, the open graph and every caller | C5, C7, C23, C6, C2, then delivery: C8 (serve and stdio MCP over existing verbs), C35 (SARIF and graph rows), C1 (contract tiers, npm and Python wrappers), and depth: C40 (bring-up harness), C41 (version cohorts) | 0 | 0 |
| W2 | Identity everywhere | C19, C18, C4, C9, C20, C21, C29 (Go test-conservation harvest), C33 (`cite`) | 0 | 0 |
| W3 | Reach, batch and history sources | C26, C14, C35 (rest of first slice), C8 (batch, overlays, result cache), C37, C22, C25, C1 (wasm) | 8 | 8 |
| W4 | Change and claims | C27, C15, C17, C13, C31, C29, C30, C33, C32 | 18 | 26 |
| W5 | Fact families and joins | C12, C11, C16, C10, C24, C34, C38, C39 | 25 | 51 |
| W6 | Composition | C36, C28 | 5 | 56 |
| Track | Dialect depth, beside every wave from the first day, in band order | C3 through C40 | deepens 5, and turns unknown into answers in all of them | |

"Fully enabled" means every capability the use case needs, including transitive prerequisites, has landed the first slice the data set scored. A capability split across waves counts at the wave where that scored slice completes: C8 and C35 at W3, C29 and C33 at W4, and C1 at W0 except for S53, which needs the wasm slice of W3. Most use cases gain partial value earlier: by the end of W1 every existing verb reaches Go, CLI, JSON-RPC, MCP, npm and Python callers, and S14, S30, S54 and S55 can start on partial answers. A use case reads Ready only when its readiness probe passes (section 3.3), so the counts above are the waves where probes are expected to pass.

## 2. What the library does today

Verified against the code at the snapshot this document was written from.

### 2.1 Surfaces

| Surface | What it does | Where |
|---|---|---|
| `pkg/lang` | `New(opts...)` returns a Reader over bytes. A Result carries symbols, spans, signatures, references, facts, `Skipped` and `Stop` reasons from closed sets, `Incomplete` and syntax error counts. Extension through data packs (`WithDialects`) and Go extractors (`WithExtractor`). Redaction withholds credential-shaped values and URL userinfo. An opt-in wazero compilation cache (`EnableCompilationCache`) writes only under a caller-given directory (I69). No result cache exists. Embedded `levels.json` and `capabilities.json`. Conformance kit `langtest`. | `reader.go`, `extend.go`, `redact.go`, `cache.go` |
| Dialects | 121 dialects. By level: L4 12, L3 57, L2 42, L1 7, none 3. Ring 1 holds 17: C, CloudFormation, C++, C#, Docker Compose, Dockerfile, GitHub Actions, Go, Helm, Java, JavaScript, Kubernetes, kustomize, Python, Rust, Terraform, TypeScript. | `pkg/lang/levels.json`, `capabilities.json` |
| Fingerprints | Structural fingerprints for Go, Python, JavaScript, TypeScript, Markdown and CUE. | `internal/extractor/*fingerprint*.go`, `internal/extractor/cuelang` |
| `pkg/lang/deps` | Per-file dependency edges for Go, Python, TypeScript and JavaScript, Rust, Java, C, Dockerfile and pack dialects, with unknowns disclosed per file (ADR-114). Resolver and declared-edge hooks, `TrustUnmeasured`. Needed-file sets (`needs`), direct-import `boundaries`, row export. Conformance kit `depstest`. | `pkg/lang/deps` |
| `pkg/lang/iac` | Resource reads (`ReadFile`, `ReadModule`) with five value classes: literal, defaulted, reference, expression, unknown. Values only on `WithValues`. Provider catalog import and open, CloudFormation replacement contract, `DiffResources`. | `pkg/lang/iac` |
| `pkg/lang/cue` | Opt-in `cue.Option()` linking CUE and Timoni extraction (with fingerprints) into a Reader, so consumers that skip it do not link cuelang. | `pkg/lang/cue` |
| `pkg/lang/view` | Pure views over a Result or tree: span lookups (HLP-1), outline, window, occurrences (Go, through `go/scanner`), links for Compose, Actions, Kubernetes and kustomize, inventory with pin classes, symbol delta, tree delta, review, rows. | `pkg/lang/view` |
| `pkg/depgraph` | `DepGraph`, `Closure` with `Complete` and stoppers, `Dependents`, `ShortestPath`, `StronglyConnected`, `WriteDOT`, `InputKey` (a cache key, not a symbol grammar). Conformance kit. | `pkg/depgraph` |
| `fathom-lang` | 31 verbs: extract, check, at, find, occurrences, window, annotate, outline, links, inventory, needs, prepare-package-record, facts, sbom, treedelta, delta, review, closure, cycles, paths, schema, rows, dialects, capabilities, resources, deps, rollup, pathfilters, boundaries, contract, catalog. Hostile files are read in a supervised child. Schemas are embedded and printable. | `cmd/fathom-lang` |
| Consumer helpers | Span lookups (HLP-1), row export (HLP-3), dependency rows (HLP-15) and the agent cookbook with function-calling tool definitions (HLP-4) are proven. File outline (HLP-2) and the program row LP-8 are open. | `docs/plans/library-roadmap.md`, `examples/lang/agenttools/tools.json` |

There is no `pkg/lang/check` package. `check` is a `fathom-lang` verb.

### 2.2 Release state

| Fact | Evidence |
|---|---|
| The newest release block is 0.26.0, dated 2026-10-28. ADR-092, which made the library, is dated 2026-11-04. No tag contains the library. | `CHANGELOG.md`, `ADR.md` |
| 167 change fragments wait in `docs/changelog/unreleased/`. | directory listing |
| The release config builds `fathom-lang`. | `.goreleaser.yaml` |
| LIB-12 (grammar licence notice) reads PASS for the offline archive proof. The hosted release run has not happened. | `docs/bench/readings/library-roadmap/lib-12-licence-notice.md` |
| LIB-1 (a tag with the library), LL-M7 (an outside module builds from the tag) and LP-1 are open. LIB-11 is closed. | `docs/plans/realignment.md`, `lang-library.md`, `library-roadmap.md` |
| The closure budget is 81 packages for the door and 82 for a consumer (T19 amendment). | `pkg/lang/closure_test.go`, `ADR.md` ADR-092 |

### 2.3 What it cannot do yet

| Gap | Evidence | Closed by |
|---|---|---|
| No versioned release and no compatibility test between tags | 2.2 | C1 |
| The capability matrix marks `treedelta` as planned, though the verb ships | `capabilities.json` views | C1 |
| No fact-key catalog. Keys are spread across packs and Go emitters | data packs, `internal/extractor` | C5 |
| No single coverage record. Gaps appear as Skipped, Incomplete, Stop, syntax error counts, free-text notes, deps unknowns, completeness flags, closure stoppers and the iac unknown class | `pkg/lang/types.go`, `pkg/lang/deps`, `pkg/depgraph` | C6 |
| No provenance header or tree digest on outputs, and no result cache | outputs, `pkg/lang/cache.go` (compilation cache only) | C7 |
| Graph composition, rollup, links stitching, SBOM and SQL kit exist only in `package main` (graph.go is 960 lines, rollup.go 825) | `cmd/fathom-lang` | C23, C35 |
| No public symbol address. `Symbol.Key` is not unique per file, and the `f:`, `d:`, `s:` and `x:` node ids and the rollup's `KIND:KEY` unit ids are private to the CLI | `pkg/lang/types.go`, `cmd/fathom-lang/graph.go`, `rollup.go` | C18 |
| Graph nodes for external targets drop package identity (`"x:" + import path`) | `cmd/fathom-lang/graph.go` | C20 |
| Symbol delta compares only Go, Python and Markdown | `pkg/lang/view/delta.go` `comparedDeltaDialect` | C19, C27 |
| Occurrences are Go-only. Rollup into units is Go-only | `view/occurrences.go`, `cmd/fathom-lang/rollup.go` | C25, C23 |
| Test conservation (removed tests, skips, dropped assertions) is Go-only and internal, and its package imports `internal/connector`, `internal/projectdir` and `internal/techpack`, which the door's closure forbids | `internal/analysis/integrity` | C29 (W2 harvest) |
| The SARIF writer is internal | `internal/verify/sarif.go` | C35 (W1) |
| The supervisor is CLI-only, so embedders have no process boundary | `cmd/fathom-lang/supervise.go` | C2 |
| No long-lived session and no batch over archives. Each verb is one process. The report builders of at, find, outline and window live in `package main` | `cmd/fathom-lang/main.go`, `at.go`, `find.go`, `window.go` | C8 (W1 serve, W3 batch) |
| Boundaries check direct imports only | `pkg/lang/deps/boundaries` | C33 (W4) |
| The cookbook policy returns only `fail` or `unknown`, so a clean tree exits nonzero | `docs/use-cases/lang-policy/verdict.rego` | C33 (W2): a pass branch that fires only when every cited family is vouched |
| Reverse closures read 0 complete in the LX-43b census under the official load-arc policy: Go 0/84, TypeScript 0/69, JavaScript 0/56, Python 0/22. LX-43b closed that census as a ceiling | `docs/plans/library-excellence.md` LX-43b | C3, C6 |
| No history source. Every tree is a directory the caller checked out, and a commit is only asserted | `pkg/lang` reads `fs.FS` only | C37 |
| No build, test or run command facts, and no reader for agent instruction files, MCP server registrations or devcontainer definitions (`git-hooks-config` is L1, `makefile`, `taskfile` and `tiltfile` L2, `package-json` L3) | `pkg/lang/levels.json` | C38, C39 |

## 3. Vision and design laws

### 3.1 Vision

Any tool that needs to know what a repository's code, configuration, CI and infrastructure say, and where that knowledge ends, links one Go module or calls one binary and gets it. The answers are closed facts in one vocabulary. They join across files, versions and repositories on exact strings. Each carries its coverage, so a consumer can act on "no" where the library vouches for it and must treat "unknown" as unknown everywhere else.

The library's first edge is trusted silence. Language servers are deep in one typed language and need a build. Scanners we have checked are single-format rule corpora that do not report what they skipped. Plan-based tools need credentials and run provider code. Model judges cannot be replayed. The library is offline, deterministic, broad and honest about its gaps.

Its second edge is joins. One fact model holds both sides of seams no single tool holds (hypothesis, ADR-112 decision 7): code to config key, source to workload, policy to resource, lockfile to import, metric to emitting line, doc sentence to symbol fingerprint, before to after.

Its third edge is calibration. Measured levels and coverage let it referee other tools and model answers about code, saying where they were silent and where they were wrong.

### 3.2 Design laws

| Law | Rule | Test that holds it |
|---|---|---|
| L1 Gaps are values | Every answer carries coverage. Unknown is never folded into yes or no. Absence is claimed only where a coverage record vouches for it. | One false `vouched` demotes that family to `unvouched` until a new reading. |
| L2 Positions and classes, never payloads | Outputs are spans, keys, classes and digests. Values, comment text and string contents stay withheld unless the caller reads its own bytes. A digest is emitted only for a file, a tree or a span holding no withheld scalar, because an unkeyed digest of a low-entropy secret can be guessed offline. | Seeded-secret corpus through every JSON verb, with every emitted digest checked against the seeds (C2). |
| L3 Determinism without execution | Same bytes and same tagged reader give the same bytes out. No model, network, build, plan shim or nondeterministic ordering. The library never runs input. | Byte-equal outputs across reruns and machines (C7). |
| L4 Feed, never judge | A closed fact vocabulary and typed three-valued claims. Policy, rule corpora, severity, query engines and products stay with Rego, CUE, SQL, SARIF viewers and the projects built on top. | Refusals in section 9. |
| L5 Pit of success | No new public Go API or JSON field answers an absence-capable question with a bare bool or an implicitly empty list. Such answers are a tri-state with grounds, and convenience helpers return an error on unknown. Surfaces that exist today keep their shape. | An exported-API lint in the gate over names in the absence catalog (C5), plus the recipe kit's negative-recipe check. |

### 3.3 Admission and cut rule

A capability lands when all three hold:

1. A filed correctness reading passes its preregistered bar against an oracle fathom does not own: a native tool, recorded output of one, or real history. Seeded mutants and property tests may add to that reading and never replace it.
2. A first use is wired into `fathom-lang` or into a cookbook recipe the gate executes.
3. Its closure cost is measured in the bundle that adds it.

A use case is marked Ready only when its readiness probe passes. A probe is a gate-executed recipe under `examples/usecases/<S-id>/`, at most about 150 lines. It imports only public surfaces (the Go module, the verbs, `serve` or the MCP mode), runs on a committed fixture tree, and asserts both the positive answer and the coverage-bounded negative answer. The atlas gains a Ready column, beside the expected Ready-at wave, generated from probe results and never hand-edited. Probes are the starting skeleton for any project that later builds the use case.

A capability is cut when its reading sits below its bar for two releases, or when a decision record finds its maintenance cost exceeds its worth. Use counts come from public importer listings, are recorded and never cut anything.

### 3.4 Scoreboard

Re-read at every library tag and filed with the keep-or-cut reading.

| Measure | Instrument |
|---|---|
| Time from clean install to first verified answer through the Go module, the CLI, the Python wrapper, the npm wrapper and the MCP mode | A scripted clean-room probe per path |
| Verbs with a Go twin, out of all verbs | API snapshot against the verb table |
| Outputs carrying coverage, out of all outputs | Schema scan |
| Vouched share per fact family | The C6 soundness reading |
| False `vouched` count, which must stay 0 | The C6 soundness reading |
| Readiness probes passing, out of the 56 scored use cases plus the LV-X cases with a probe | The probe harness |

## 4. Target architecture

### 4.1 Layers

Imports point only downward. The table runs from the bottom layer up. A family import test with seeded forbidden edges enforces the direction (ADR-113 decision 6, adopted by ADR-121), and every new package joins the closure test with its own allowed set.

| Layer | Packages | Holds | Capabilities |
|---|---|---|---|
| Leaves (bottom) | new `pkg/lang/coverage` (standard-library leaf, imported by every layer), new `pkg/lang/export` (standard-library writers over their own input types), new `pkg/lang/gittree` (standard-library leaf, never imported by the door) | Coverage record, algebra helpers, embedded fact-key catalog. SARIF, CycloneDX evidence, in-toto, SCIP, SQL DDL and schema-compatibility writers. Read-only `fs.FS` over a git object store | C1 (schema compatibility), C5, C6, C35, C37 |
| Read | `pkg/lang`, `pkg/lang/cue`, `pkg/lang/iac`, `pkg/lang/deps` | Bytes in, per-file facts out. Dialects, packs, redaction, fact families | C2, C3, C10 to C16, C17 (policy match), C38, C39 |
| Identity | `pkg/lang` (pure functions, no new imports) | Address grammar, fingerprint normalization, package refs | C18 to C20 |
| Views | `pkg/lang/view` | Per-file and per-tree pure views: segment, roles, suppressions, occurrences, resolve, symbol delta, tree delta, lineage, review, test conservation | C4, C9, C17 (suppressions), C21, C25, C27 (symbol delta), C29 (Go test conservation) |
| Relate | `pkg/depgraph`, new `pkg/depgraph/compose` | Graph engine, composition, rollup, links, multi-root stitching, entry points and fan-in, reachability, graph diff, graph rows. `compose` imports `view` | C22 to C26, C27 (graph diff) |
| Change | new `pkg/lang/change` | Operators that need both `view` and `compose`: graph-aware review, receipts, hazards, alignment, mutants, history walk, context packs, estate documents. Delta, tree delta and review stay in `view`, because forwarders in `view` would import `change`, which imports `compose`, which imports `view` | C28 to C32, C34, C36 |
| Claim | new `pkg/lang/claim` | Three-valued claim checker and the caller-driven check kernel (HZ-13 onward). Imports only `pkg/lang`, `iac` and `coverage`, and takes arcs as caller data | C33 |
| Process (top) | new `pkg/lang/supervise` | Supervisor, batch sharding, `serve`, overlays and the stdio MCP mode. Only binaries and embedders that choose the process boundary import `supervise` | C2 (supervisor), C8 |

`fathom-lang` becomes a thin verb table: flags in, package calls out. Every verb gets a Go twin.

### 4.2 Records and identity

Four record kinds carry everything: Fact, Arc, Coverage and Claim. Each has one Go struct, one nested JSON projection and one row projection, generated from one definition. Every position uses the T21 authored range: zero-based byte offsets, one-based lines, UTF-8 byte columns, exclusive end.

| Identity | Definition |
|---|---|
| Reader | Library version plus capability-matrix, catalog and options digests. Output is a pure function of input bytes and reader identity, which makes it the cache key and the provenance header. The binary digest is an informational field, because it differs by platform. |
| Tree | Framed SHA-256 over sorted path and content digest of an `fs.FS`, with mode normalized so `os.DirFS`, `embed.FS`, tarballs and `gittree` agree. A commit stays caller-asserted unless the tree was read through C37, in which case the git tree id is verified against the bytes read. |
| Root | A caller-declared root name, never a filesystem path (ADR-011). Cross-root arcs exist only where both sides declare the same package identity exactly: the manifest name `deps` already reads until C20 lands, the purl after. |
| File | Root plus repository-relative slash path, with content digest. |
| Symbol address | `<path>#<qualified-name>[~<disambiguator>]`. The disambiguator is the signature-fingerprint prefix first, then the ordinal among equals (two Go `init` functions in one file share a key today). Inserting a symbol renumbers only symbols in the same file that share its name and signature fingerprint. Addresses are location identities. Lineage records bridge moves. |
| Package | purl where a pin or lockfile proves it, `unit:<ecosystem>:<root>/<unit-path>` for in-tree units. Absent, with the gap recorded, where the mapping is unmeasured (Python today). |
| Graph node | The prefixes `f:`, `d:`, `s:` and `x:`, and the rollup's `KIND:KEY` unit ids, become a published grammar with a parser and a round-trip test. `x:` becomes purl when known. |
| Fact key | Templates (`kustomize.resources[].path`) are separate from instance keys (`kustomize.resources.0.path`). Joins across versions use template plus subject address. The template lands as an added field. |

### 4.3 How incompleteness travels

The nine existing gap shapes stay, because they are compatibility surface. Each is projected into one Coverage record per scope (file, unit or tree) and fact family. State is `vouched`, `partial` or `unvouched`. Grounds come from a closed code set, and each ground is `may-hide` or `cannot-hide`. Free-text notes gain a closed code.

Composition rule: an operator's output coverage is the meet of the coverage of its read set. No join, union or second source raises it (the library form of proposed invariant I77, ADR-105). A delta is vouched only when both trees are. An affected set is exact only when every reverse-path stopper is `cannot-hide`. A consumer reads any unrecognized code as the weakest state. Coverage crosses formats intact: SARIF result kind `open`, CycloneDX composition aggregates, a coverage row kind in every row export, the in-toto predicate.

Open-world SQL turns missing rows into "no". Three guards close that: coverage rows ship in every export, the recipe kit fails any negative recipe that does not join coverage, and negative claims have one sanctioned path, the claim checker.

### 4.4 Contracts

| Tier | Promise | Entry |
|---|---|---|
| Experimental | Emitted only behind an explicit flag | First slice of a new surface |
| Provisional | May change in a minor release, with a change note | Reading at its bar |
| Stable | Frozen names, closed sets that only grow, additive minors. Removal needs a contract major after one deprecated minor | Reading at its bar and two releases without a break |

The contract version is separate from the module version (one module, ADR-070). Under the LP2-52b ruling of 2026-12-25, a native JSON document names its schema and stability tier in optional top-level `schema` and `tier` fields. A stream with a header names them there. A headerless stream or foreign format keeps its existing shape. Provenance and coverage stay only where the command computes them. Existing fields stay in place under the additive compatibility rule of `scope.md`. A Go package declares its tier in its package doc and in the API snapshot, and an experimental Go package lives under an `x/` path. Framed JSON Lines streams have a header and a footer carrying counts and digests so readers can detect truncation. `pkg/depgraph` and `compose` enter the surface as provisional at the first library tag. `InputKey` keeps byte compatibility.

### 4.5 Four ways in

| Path | Guarantee |
|---|---|
| Go module | Full contract, in-process. The plain Reader is safe against slow input, not hostile input. Hostile input goes through `supervise.Supervised`, which re-execs a supervisor entry point or runs a `fathom-lang` binary pinned by digest. If the re-exec entry hook is not installed and no pinned binary is given, `Supervised` fails closed with a typed error and never reads in-process. A gate test covers both modes. The plain Reader still starts no process. |
| One-shot verbs | Exist today. Static binaries per platform. npm and Python wrappers of the binaries are assembled by a Go release tool and published through the registry's HTTP API or a manual owner step, so no Node, npm or pip runs in build, gate or CI. |
| `fathom-lang serve` | JSON-RPC 2.0 over stdio. Methods are the verbs, and every request names a tree digest. `overlay(base_digest, changes)` takes path-to-bytes changes, deletions or a unified diff, applies them in memory (refusing on context mismatch) and returns a new tree digest that later requests may name. Overlays are never written to disk and end with the session. Answers are byte-equal to one-shot verbs on the materialized tree. A `describe` method returns the tool table, and a stdio MCP mode is generated from it. |
| WASI or js/wasm | Byte-equal goldens with native, or a recorded no-go. States its weaker guarantee: no process boundary. |

TypeScript and Python types are generated from the schemas and golden-tested. They are not compiled in CI, and that gap is stated.

A design-law test holds `serve`: overlay answers equal the answers from writing the overlay to a fresh directory and running the one-shot verbs.

### 4.6 Extension without forking

Existing hooks stay: packs, Go extractors, deps resolvers, declared edges, `TrustUnmeasured`. New hooks: pack-declared fact families under `x.<namespace>.` (never a built-in key), pack call tables for literal arguments (C14), pack link families and mutation operators, and exported coverage helpers so a third-party analysis computes coverage by the built-in rules. Every extension reads `unmeasured` and `partial` until its author runs the conformance kits and supplies a reading. Code extensions are compiled Go only. Non-Go authors extend through pack data.

### 4.7 Performance

Costs scale with change size. Per-file results are cached by content digest and reader identity in a result cache that C7 adds (none exists today). Tree views recompute from cached facts, and the composed graph rebuilds from the changed digest set. Parallel reads merge in sorted order. Budgets (per-file memory, per-tree bytes, warm queries per second, batch files per minute with a parser-bomb mix) are baselined, frozen and re-read before they are advertised.

## 5. Use-case atlas

56 use cases in six worlds. Value is 1 to 5 from the data set. "Ready at" is the wave where every needed capability has landed its scored first slice (section 1), so the readiness probe is expected to pass there. "Completed by" is the last capability to land. "Ranked step" is where the same use case would complete under strict ranked order, without the release moved first. "Plus depth track" means full depth also needs C3 slices for the languages involved.

#### Agents and model training (12)

| Id | Use case | Who builds it | Value | Ready at | Ready | Completed by | Ranked step |
|---|---|---|---|---|---|---|---|
| S7 | Symbol-level corpus dedup, decontamination and quality filtering | Code-model data teams, benchmark maintainers | 4 | W3 plus depth track | no probe | C8 | 32 |
| S14 | Process analytics over agent trajectories | Teams studying or rewarding agent behaviour | 3 | W3 | no probe | C8 | 14 |
| S2 | Hermetic structural reward and reward-hack detector | RL teams training coding models, agent eval teams | 5 | W4 | no probe | C33 | 23 |
| S5 | Symbol-addressed editing with compare-and-swap | Agent frameworks, codemod engines, editor refactor commands | 5 | W4 | no probe | C30 | 25 |
| S13 | Trust-graded datasets for evals and empirical research | Model eval teams, mining-software-repositories researchers | 4 | W4 plus depth track | no probe | C31 | 33 |
| S11 | Grounded citation checking for answers about code | Code-QA assistants, doc generators, PR-description writers | 3 | W4 | no probe | C33 | 23 |
| S1 | Offline hallucination and slopsquat gate for agent patches | Agent harness authors, review bots, platform teams running agents at scale | 5 | W5 | no probe | C16 | 28 |
| S3 | Secret-safe, injection-hardened navigation of untrusted repositories | Hosted agent platforms, security-research agents | 5 | W5 | no probe | C34 | 30 |
| S4 | Guardrail for agent-edited infrastructure | Platform teams letting agents change Terraform, Kubernetes and CI | 5 | W5 | no probe | C11 | 27 |
| S6 | Budgeted, gap-stating context packing | Coding agents, AI review bots, editor assistants | 4 | W5 | no probe | C34 | 30 |
| S8 | Generating solvable, self-contained coding tasks | Benchmark builders, RL environment authors | 4 | W6 | no probe | C36 | 34 |
| S12 | Multi-agent work partitioning and conflict prediction | Orchestrators running parallel agents on one repository | 3 | W6 | no probe | C28 | 36 |

#### Tool-builder primitives (3)

| Id | Use case | Who builds it | Value | Ready at | Ready | Completed by | Ranked step |
|---|---|---|---|---|---|---|---|
| S54 | Negative-answer oracle for coding agents | Builders of agent harnesses and MCP code tools | 5 | W3 plus depth track | yes | C25 | 32 |
| S55 | Structural chunker and incremental re-embedder for code RAG | Code search and retrieval pipeline builders | 4 | W3 | no probe | C35 | 9 |
| S56 | Replayable edit receipts as supply-chain attestations | Organizations under in-toto or SLSA that must account for agent-authored commits | 4 | W4 | no probe | C30 | 25 |

#### Engineering workflow (11)

| Id | Use case | Who builds it | Value | Ready at | Ready | Completed by | Ranked step |
|---|---|---|---|---|---|---|---|
| S38 | Zero-config structure layer for editors in config and build dialects | Editor plugin authors, terminal UIs, code browsers | 3 | W3 | no probe | C22 | 24 |
| S30 | Evidence layer for AI PR reviewers and PR shape classification | Review bots and vendors fighting false positives | 5 | W4 | no probe | C29 | 22 |
| S29 | Cross-language semver gate with real-usage evidence | Library maintainers, release bots, package registries, update bots | 4 | W4 | no probe | C15 | 21 |
| S32 | Documentation and spec drift anchors | Docs-as-code teams, API platform teams, agents writing docs | 4 | W4 | no probe | C27 | 19 |
| S37 | Rename, move and migration conservation verifier | Refactoring tools, LLM-driven migration teams, IDE vendors | 4 | W4 | no probe | C33 | 25 |
| S36 | Symbol-stable history, ownership and churn | Engineering analytics, CODEOWNERS automation | 3 | W4 | no probe | C32 | 35 |
| S10 | Safe-skip polyglot test selection | Coding agents in the inner loop, CI owners of polyglot monorepos | 4 | W5 | no probe | C10 | 29 |
| S31 | Proven CI trigger filters: correctness linter and spend reduction | CI config owners, engineering-productivity teams | 4 | W5 | no probe | C10 | 29 |
| S35 | Plan-free provider upgrade and migration assistant | Platform engineers upgrading providers or moving to OpenTofu | 4 | W5 | no probe | C12 | 20 |
| S33 | Minimal-context extraction: splits, vendoring, sandboxes, build contexts | Monorepo splitters, agent sandbox builders, container build optimizers | 3 | W5 | no probe | C10 | 29 |
| S28 | Formatting-aware semantic merge driver | Teams with long-lived branches, merge queues, stacked diffs | 4 | W6 | no probe | C28 | 36 |

#### Governance, security and operations (12)

| Id | Use case | Who builds it | Value | Ready at | Ready | Completed by | Ranked step |
|---|---|---|---|---|---|---|---|
| S17 | Source-to-workload map: what does this commit deploy | Release engineers, change managers, progressive-delivery systems | 5 | W3 | no probe | C22 | 18 |
| S21 | Typed incident diff between release artifacts | Incident commanders, on-call engineers | 4 | W4 plus depth track | no probe | C29 | 32 |
| S25 | Fleet deprecation census and migration estimator | Platform teams planning upgrades across hundreds of repositories | 4 | W4 | no probe | C32 | 35 |
| S15 | Credential-free IaC change forecast for any PR, forks included | Platform teams and maintainers who cannot expose cloud credentials to fork CI | 5 | W5 | no probe | C12 | 22 |
| S16 | Config key contract between code and deployment | SRE and platform teams | 5 | W5 | no probe | C24 | 31 |
| S19 | Value-free sensitive-slot audit | Security teams, hosted scanning vendors | 4 | W5 | no probe | C12 | 20 |
| S20 | Policy coverage map | Policy-as-code owners running several engines | 4 | W5 | no probe | C24 | 31 |
| S22 | Build hermeticity and remote-fetch integrity audit | Supply-chain teams working toward SLSA levels | 4 | W5 | no probe | C11 | 27 |
| S23 | Source-evidenced SBOM with reachability and VEX | Vulnerability management, CRA-readiness compliance teams | 4 | W5 | no probe | C16 | 28 |
| S24 | IAM privilege-widening gate | Cloud security reviewing policy changes | 4 | W5 | no probe | C12 | 22 |
| S27 | Execution-free trust index and upload triage for registries | Registry operators, marketplace curators, malware triage pipelines | 4 | W5 | no probe | C16 | 28 |
| S26 | Mutation testing for policy-as-code | Authors of Rego, Kyverno and CUE suites | 3 | W5 | no probe | C12 | 33 |

#### Knowledge and estates (11)

| Id | Use case | Who builds it | Value | Ready at | Ready | Completed by | Ranked step |
|---|---|---|---|---|---|---|---|
| S46 | Game asset and script dependency map | Game studios on Unity, Godot or custom engines | 4 | W3 plus depth track | no probe | C22 | 32 |
| S34 | Polyglot architecture fitness with a living map | Architects and staff engineers in polyglot organizations | 4 | W4 | no probe | C33 | 23 |
| S47 | Modding and scripting API compatibility ledger | Game and tool teams exposing Lua, Luau or C# APIs | 3 | W4 | no probe | C15 | 26 |
| S48 | Structural teaching and polyglot autograding | Instructors, bootcamps, interview platforms | 3 | W4 | no probe | C33 | 33 |
| S41 | Licence obligation reachability | Open-source program offices and legal teams | 4 | W5 | no probe | C16 | 28 |
| S42 | Ownership graph and orphan risk | Engineering leaders running ownership programs | 4 | W5 | no probe | C10 | 29 |
| S43 | Pre-plan cost and capacity read | FinOps and capacity planners | 4 | W5 | no probe | C12 | 20 |
| S44 | Onboarding first-week map | New engineers, contractors without a mentor | 4 | W5 | no probe | C34 | 30 |
| S45 | Static data lineage and privacy data map | Data governance, privacy engineering and DPO offices | 4 | W5 | no probe | C24 | 31 |
| S39 | Self-assembling service catalog | Developer-portal and platform teams | 5 | W6 | no probe | C36 | 34 |
| S40 | Clean-room due diligence and escrow x-ray | Acquirers, diligence firms, escrow agents, vendor-risk teams | 5 | W6 | no probe | C36 | 34 |

#### Frontier (7)

| Id | Use case | Who builds it | Value | Ready at | Ready | Completed by | Ranked step |
|---|---|---|---|---|---|---|---|
| S53 | Serverless, client-side code intelligence | Browser extensions, air-gapped portals, sovereign review sites | 3 | W3 | no probe | C1 (wasm slice) | 24 |
| S9 | Edit warrants: structural permission layer for agents | Agent hosts, platform teams that let agents open PRs | 5 | W4 | no probe | C33 | 23 |
| S50 | Structural archaeology: bisect on facts | Incident responders, security investigators | 4 | W4 | no probe | C32 | 35 |
| S51 | Interface estate: one breaking-change model across IDLs | API platform teams, schema registry vendors | 4 | W4 | no probe | C15 | 19 |
| S18 | Re-derivable compliance ledger and signed property attestations | GRC engineers, auditors, supply-chain attestation pipelines, cyber insurers | 5 | W5 | no probe | C11 | 27 |
| S49 | Observability coverage map | SRE teams, observability vendors | 4 | W5 | no probe | C24 | 31 |
| S52 | Polyglot CI/CD trust-boundary map and posture | AppSec, CI platform owners, OSPOs across many CI platforms | 4 | W5 | no probe | C11 | 27 |

### 5.1 Further use cases

Added in this document to widen the horizon. They are not scored. "Ready at" is computed from the listed needs and their prerequisites the same way as above. LV-X13 to LV-X25 were added after scoring, from review.

| Id | Use case | Story | Needs | Ready at | Ready |
|---|---|---|---|---|---|
| LV-X1 | Affected-function advisories | From a fix commit, derive the changed symbols and their body fingerprints for a vulnerability advisory. Consumers then check their own trees and vendored copies for the vulnerable bodies, offline. | C27, C19, C18, C21, C20 | W4 | no probe |
| LV-X2 | Vendored-copy and fork finder | Stream a fleet and find copied functions by fingerprint, with generated and vendored roles marked, so a fix reaches every copy. | C19, C9, C8, C2 | W3 | no probe |
| LV-X3 | Backport carrier | Carry a fix across release branches by lineage and three-way splice, refusing with a reason where the target symbol diverged. | C21, C28, C30, C27 | W6 | no probe |
| LV-X4 | Feature-flag ledger | A pack call table for flag SDK reads joins flag keys in code to flag configuration: live, dead, undeclared or computed. | C14, C24, C6 | W5 | no probe |
| LV-X5 | Localization key audit | Translation keys used in code joined to message catalogs: missing, unused, computed. | C14, C24, C6 | W5 | no probe |
| LV-X6 | Event topic contract map | Producer and consumer topic names in code joined to schema files and infrastructure topics, with schema surface deltas. | C14, C24, C15, C6 | W5 | no probe |
| LV-X7 | Schema migration hazard gate | SQL DDL and Prisma surface deltas classed: dropped column, narrowed type, new required field. | C15, C27, C29 | W4 | no probe |
| LV-X8 | Polyglot build-file bootstrapper | Generate build targets for a hermetic build system from the composed graph, unit roles and package identity, with stoppers listed where a target cannot be proven. | C23, C9, C20, C10 | W5 | no probe |
| LV-X9 | Durable agent memory anchors | An agent stores notes against symbol addresses and fingerprints. Lineage carries them across moves, and a stale anchor says so. | C18, C21, C7, C8 | W3 | no probe |
| LV-X10 | Route and spec drift | HTTP route registrations in code (literal paths through a call table) joined to OpenAPI operations: undocumented, unimplemented, computed. | C14, C15, C24 | W5 | no probe |
| LV-X11 | Open-source health dossier | A reproducible offline dossier per project for foundations and funders: syntax health, pin firmness, test roles, build inputs, refusals. | C36, C9, C11, C35, C7 | W6 | no probe |
| LV-X12 | Clean-room separation evidence | Fingerprint overlap between two codebases at function granularity, with provenance. The facts only. Any legal conclusion stays with the consumer. | C19, C4, C8, C7 | W3 | no probe |
| LV-X13 | Agent trust-boundary map | What an agent auto-runs, is told or registers on opening a repository: commands that run on open, MCP server registrations, instruction-file regions marked as spans. We know of no tool that reads this across ecosystems (hypothesis, ADR-112 decision 7). | C39, C11, C6 | W5 | no probe |
| LV-X14 | Cryptography bill of materials for post-quantum migration | Crypto API call sites from a call table, algorithm and key-size literals as an allowlisted non-secret class, emitted as CycloneDX CBOM components. | C14, C35, C6 | W3 | no probe |
| LV-X15 | AI bill of materials and model call-site inventory | Model ids, model SDK calls and prompt-template files, for AI-governance registers. | C14, C16, C35 | W5 | no probe |
| LV-X16 | Repository recipe for agents and RL environments | Build, test and lint commands with their working directories, declared inputs and the families that could not be read, answered offline. | C38, C9, C10 | W5 | no probe |
| LV-X17 | Re-derivable traceability matrix for regulated software | Requirement ids in docs, tests and comments anchored to symbol addresses and fingerprints, with staleness from lineage. | C4, C18, C19, C21, C14 | W3 | no probe |
| LV-X18 | Edge-to-handler attack-surface map | Proxy and ingress routes joined to code route registrations as candidates with a named strategy, unauthenticated paths as a class. | C22, C14, C24 | W5 | no probe |
| LV-X19 | Structural snapshot tests | Commit a digest of the public surface, dependency edges and boundaries, and fail on an unintended change in any admitted language with no configuration. | C7, C15, C27 | W4 | no probe |
| LV-X20 | Proven CI cache keys | Per-job input sets as cache keys, widened to the whole tree at any stopper (`InputKey` exists). | C10, C26, C7 | W5 | no probe |
| LV-X21 | Tool-honesty benchmark | Grade a code-intelligence tool, or a model's answers about code, against facts with coverage, separating silent from wrong. | C6, C35 | W3 | no probe |
| LV-X22 | Smart-contract upgrade safety | Storage-layout conservation between Solidity versions (L2 today) as a hazard class. | C29, C3 | W4 plus depth track | no probe |
| LV-X23 | Port parity ledger | Surface correspondence for language ports, with unmatched symbols listed. | C15, C18 | W4 | no probe |
| LV-X24 | Accessible code navigation | Outline, segment and occurrences as screen-reader landmarks across admitted dialects. | C4, C8 | W3 | no probe |
| LV-X25 | Notebook-to-pipeline lineage | Jupyter (L2) imports and data paths joined to pipeline code. | C9, C14 | W3 | no probe |

## 6. Capability roadmap

Each wave lists capabilities in build order, the first slice, and the proof that exits it. Plan rows live in `docs/plans/library-platform.md` with the LP2- prefix, one plan section per wave, each bound to a symbol new in its change, and flip only when `fathom verify` proves them.

Parallel lanes: capabilities with no prerequisite (C10, C11, C12, C13, C15, C16, C22, C37) may start in any wave after W0, and C38 may start once C9 lands in W2. A wave places them by priority, not by dependency. Starting them early brings W5 use cases forward once their W4 prerequisites land.

### W0. Release what exists

Theme: nothing below reaches anyone without a tag.

| Capability | First slice | Exit proof |
|---|---|---|
| C1 | LIB-1 tag over green Linux CI, LIB-12's hosted notice run riding it, closure budget re-read at 81 and 82, matrix fixed so shipped verbs read shipped. The compatibility promise is worded so new top-level fields are additive, which lets the C7 envelope land without a contract major. | `LL-M7 verdict: PASS` from a clean outside module pinned to the tag. LP-1 flips. |

Unlocks: every tagged consumer. Tool builders can pin a version for the first time.

### W1. Trust, the open graph and every caller

Theme: make absence stateable, put the graph in the library, and deliver every existing verb to every kind of caller. The delivery slices follow a delivery rule, not priority (section 7).

| Order | Capability | First slice | Exit proof |
|---|---|---|---|
| 1 | C5 Fact-key catalog | Read the facts declarations of the 47 `doc.json` packs (two declare facts today) and hand-write the Go-emitted families, which carry nearly every family. Key templates as an added field | Gate fails on any emitted key missing from the catalog. Catalog digest stable across reruns. |
| 2 | C7 Provenance | Header on facts, review, sbom and closure outputs. Tree digest over `fs.FS` with normalized mode. Reader identity emitted, not yet a cache key | Byte-equal outputs across two runs and two machines of one platform from the same tag and tree digest. One changed byte changes exactly that input's digest and the tree digest. |
| 3 | C23 Composed graph builder | Move graph, rollup and links composition into `pkg/depgraph/compose`, CLI as first caller, re-anchoring the claimed rows that name the moved functions | CLI output byte-equal before and after the move. `compose` closure measured and never imported by the door. |
| 4 | C6 Coverage record | Project the iac read set (HZ-3) and the deps unknowns (ADR-114) into one record. Value domains and absence meanings for every catalog key. New work only for facts neither covers. It cites the matrix cell and defines no parallel bar | Zero false `vouched` on seeded deletion mutants checked against a mandatory native listing per family. Vouched share published per family. |
| 5 | C2 Hostile-input boundary | Seeded-secret corpus across ring-1 dialects through every JSON verb, parser-bomb corpus through the supervisor, written threat model, then `supervise.Supervised` (fails closed without its hook) | Zero leaked seeded secrets and no emitted digest equal to a seed's. Every bomb ends Incomplete within the deadline and the parent survives. The memory cap is worded as best effort. Gate regression test. |
| 6 | C8 delivery | `serve` over at, find, outline, window and closure for one root, after their report builders move out of `package main`. The stdio MCP mode generated from the tool table | Serve and MCP answers byte-equal to one-shot verbs. A test fails when the tool table and the MCP tool list differ. |
| 7 | C35 delivery | SARIF writer moved to the `export` leaf and wired to boundaries and review. Graph rows with recursive SQL recipes | The SARIF validator passes and a code-scanning service ingests a sample. SQL recipe answers equal the closure verb's. |
| 8 | C1 contract and wrappers | Tiers, the envelope and a schema-compatibility test between tags. npm and Python wrappers of the binaries with generated types | The schema test fails on any removed or retyped key. Wrappers install and run the goldens. |

Unlocks: no use case completes. 42 use cases rest on C5 and 41 on C6. Every existing verb reaches Go, CLI, JSON-RPC, MCP, npm and Python callers, and S14, S30, S54 and S55 can start on partial answers.

### W2. Identity everywhere

Theme: facts join on exact strings across files, versions and repositories.

| Order | Capability | First slice | Exit proof |
|---|---|---|---|
| 1 | C19 Fingerprints | Java, Rust and C# structural fingerprints. Byte tier for every L3+ code dialect with proven spans, never for a span holding a withheld scalar. Per-language normalizations declared in a v2 contract, and delta accepts v1 and v2 | Formatter-invariance reading per language under the declared normalizations. A single-token mutation changes the body fingerprint at 1.000. |
| 2 | C18 Symbol address | Publish the address grammar and the node-ID parser with round-trip tests. `resolve` for Go, Python, TypeScript, Java and Rust | Addresses unchanged across formatting-only and unrelated edits on a mutation corpus. A duplicate in another file changes no address. |
| 3 | C4 Lossless segmentation | `segment` view for Go, Python, TypeScript and Markdown with named gap regions, plus comment and string spans | Concatenation equals input for every admitted dialect. Lexical class boundaries agree with the native tokenizer on a sample at 1.000, with interpolation forms listed where they read unknown. |
| 4 | C9 File and unit roles | File class (LX-44) for Go, Python, TypeScript and Java with the rule id per decision. Test-unit membership for Python and TypeScript. Entry points and fan-in in `compose` | 1.000 precision against native test discovery, recall published. Generated-file marking checked against header conventions. |
| 5 | C20 Package identity | purl on graph nodes for Go, npm and Cargo. Python refused with a stated reason | purl validator passes. No ref where the mapping is unmeasured. |
| 6 | C21 Symbol lineage | Exact cross-file moves and same-body renames for Go and Python, computed in `view` and reported by `treedelta` | Zero false `moved` on a seeded refactor corpus. Equal-fingerprint ties read unknown. Recall published. |
| 7 | C29 harvest | The go/ast test-conservation core of `internal/analysis/integrity` moves to `view` and is wired into review. Its connector, projectdir and techpack uses stay behind, calling the moved core | Zero disagreement with the internal detector on recorded history, and labelled real test removals from history all found. |
| 8 | C33 `cite` | `cite` for defines, encloses and imports with coverage. The cookbook `verdict.rego` gains a pass branch that fires only when every cited family is vouched | Zero `yes` on claims seeded false. Zero `no` where coverage is unvouched. A clean fixture tree passes the policy. |

Unlocks: no use case completes. Partial value: agents cite stable addresses, chunk files losslessly and get a policy that can pass.

### W3. Reach, batch and history sources

Theme: answer reachability soundly, read many trees and whole histories, and finish the interchange formats.

| Order | Capability | First slice | Exit proof |
|---|---|---|---|
| 1 | C26 Reachability | `affected` with an exact core and a stopper-widened superset over the composed graph. Witness paths for file and package targets | "Not affected" never wrong over at least 200 seeded faults across three subjects with full suites on recorded history. Superset size published. Cut when the superset is not much smaller than the full set. |
| 2 | C14 Literal call-site arguments | A generic call-table engine and two tables: env-var reads in Go, Python, TypeScript and Java, and one route-registration table. Literal versus computed key. The threat model names this key-name exception first | Zero computed keys reported as literal. Only table-declared key names emitted. |
| 3 | C35 rest of first slice | CycloneDX evidence fields, never a VEX status | CycloneDX validator passes on every output. |
| 4 | C8 batch and overlays | `--archive` tarball input for batch extract, resumable JSON Lines with header and footer rows. `overlay` in `serve`. A content-addressed result cache keyed by reader identity and content digest | A killed shard resumes to identical output. Overlay answers equal one-shot verbs on the written overlay. A cached read equals a cold read. Throughput reading published. |
| 5 | C37 Git tree source | A pure-Go, read-only `fs.FS` over a repository's object store (loose objects and packfiles, zlib and delta decoding) with limits on object size and delta depth. Each git tree id is verified against the bytes read. No git binary, no network | Tree listings and blob bytes equal recorded `git ls-tree` and `git cat-file` output on pinned repositories. A corrupted object is refused, never read. |
| 6 | C22 Link families | Dockerfile build-context links and image-name matching from build to manifest. Then the Terraform cross-file reference count gates Terraform links | Each family checked against its native truth. Unresolved arcs read unknown, never dropped. Registry-default image matches flagged as candidates. |
| 7 | C25 Occurrences and bindings | Occurrences for Python, TypeScript and Java. Import-narrowed binding for Python and TypeScript, candidates typed so they cannot reach claim fields | Precision and recall per strategy against SCIP indexers, precision 0.95 for non-candidate output. A strategy below its bar ships as candidate-only. |
| 8 | C1 wasm | WASI or js/wasm target | Wasm goldens byte-equal to native, or a recorded no-go. |

Unlocks 8: S7, S14, S17, S38, S46, S53, S54, S55. Flagships: S17 source-to-workload map, S54 negative-answer oracle for agents, S55 structural chunker for code retrieval.

### W4. Change and claims

Theme: every before and after becomes typed, attributed and checkable.

| Order | Capability | First slice | Exit proof |
|---|---|---|---|
| 1 | C27 Structural delta | Symbol delta for JavaScript, then TypeScript and Java. Graph diff between two composed graphs. After C15 and C17 land, fact-family deltas for IDL surface and policy match | Applying reported changes to before-spans reproduces the after-tree. Zero silent bytes. Every unaccounted byte lands in a named residue. |
| 2 | C15 API surface | Visibility for Go, Python, TypeScript and Java. Protobuf and OpenAPI surface family | Exported sets agree with native listings. IDL surface agrees with surface-diff tools at 1.000. Retype versus alias reads unknown without type information. |
| 3 | C17 Waivers, then policy match | Suppression family for Go, Python, TypeScript and Terraform first, using C4 spans. Then Kyverno and Gatekeeper match targets | Suppression recall 1.000 for literal markers. Match targets agree with each engine at 1.000. Computed matches read unknown. |
| 4 | C13 Provider catalogs | Catalog diff between two imported versions of one provider. Lockfile to catalog binding (HZ-4b) | Catalog diff agrees with the provider schema diff at 1.000. Attributes without a replacement source read unknown, never "in place". |
| 5 | C31 Typed mutants | Operators for pin, permission, sensitive-slot and test-assertion families, with expected fact deltas | Re-read shows the expected delta at 1.000. Never the only evidence for another capability: paired with a native oracle or real history. |
| 6 | C29 Hazard classes | Python and TypeScript test conservation, then replacement forecasts from catalog facts and a semver candidate class on a narrowly defined overlap, in `change` | 100 percent kill per class on mutants plus held-out real hazards from history. Zero hazards on formatting-only changes. |
| 7 | C30 Edit receipts | `receipt` over two trees with a declared address list for Go, Python and TypeScript. `receipt` and `review` also accept a base tree and a unified diff. Fingerprint precondition in `resolve` | Attributed bytes sum to changed bytes on the corpus. Stale preconditions always refused under concurrent-edit replay. |
| 8 | C33 Claim checker | `cite` for references. Boundaries v2 with transitive `no_path` and witness paths. Structural claim kinds only | Zero `yes` on claims seeded false. Zero `no` where coverage is unvouched. Unknown share published per kind. |
| 9 | C32 History walk | `bisect` over a list of trees, or a commit range read through C37, with pin-class predicates first | Flip found exactly on seeded histories. Unknown at any unreadable step. Cache hit rate published. |

Unlocks 18: S2, S5, S9, S11, S13, S21, S25, S29, S30, S32, S34, S36, S37, S47, S48, S50, S51, S56. Flagships: S2 hermetic structural reward, S5 symbol-addressed editing with compare-and-swap, S9 edit warrants for agents, S30 evidence layer for review bots, S50 structural archaeology.

### W5. Fact families and joins

Theme: the seams no single tool holds.

| Order | Capability | First slice | Exit proof |
|---|---|---|---|
| 1 | C12 Infrastructure values | Sensitive-slot class for Compose, Actions and Helm values. Sizing facts through a closed allowlist of non-secret slots | Literal 1.000 and defaulted 0.99 against hand-labelled slots. Zero values on the seeded-secret corpus. |
| 2 | C11 Supply-chain facts | Actions and GitLab triggers, permissions and untrusted-expression sites. Dockerfile remote fetches with integrity. A closed class with no severity | Recall against recorded workflow-linter findings at a stated bar. Zero false "pinned with integrity". |
| 3 | C16 Lockfile and licence facts | Lockfile census (LX-48), npm and Cargo lockfile facts with spans and scope, SPDX fields from manifests | Package sets agree with recorded native lockfile tool output on every pinned-corpus file. One disagreement keeps that ecosystem facts-only. |
| 4 | C10 Path patterns | One engine from the Actions and Docker matchers, plus a CODEOWNERS dialect | Zero disagreements with recorded reference-matcher output on a generated pattern corpus. |
| 5 | C24 Key joins | Env-var join from Go, Python and TypeScript readers to Kubernetes, kustomize and Compose writers, emitted as candidates with a named strategy (literal key equality) under LX-D5 | Seeded one-sided renames detected at 1.000. "Read nowhere" only where every reader dialect is vouched, stated as unmatched-under-strategy. |
| 6 | C34 Context packs | `pack` in `change` for diff anchors over Go, Python and TypeScript with an omitted list. Byte and line budgets only | Byte-equal plans across reruns. Needed-definition share at a fixed budget at least the repository map's at equal budget. |
| 7 | C38 Command entry points | Build, test, lint and run commands as closed facts from makefile, taskfile, package-json scripts, GitHub Actions and GitLab CI run steps, Dockerfile RUN and tiltfile: a span plus its target, task or script name, never its text, with working directory, declared inputs and the families not read. A justfile dialect enters only by measured admission | Commands agree with each tool's own listing (`make -pn`, `task --list-all`, the package.json scripts keys) on a pinned corpus at 1.000. Unreadable steps read unknown. |
| 8 | C39 Agent configuration surface | Instruction files (AGENTS.md and similar instruction markdown, editor rule files), MCP server registration files, devcontainer definitions and git hook configs. Closed classes: commands that run on open, referenced paths present or missing, network-capable tool registrations, and instruction regions as spans only (law L2). New dialects enter only by measured admission | Each class agrees with a hand-labelled corpus at a bar stated before the reading. Zero text emitted from instruction regions on the seeded-secret corpus. |

Unlocks 25: S1, S3, S4, S6, S10, S15, S16, S18, S19, S20, S22, S23, S24, S26, S27, S31, S33, S35, S41, S42, S43, S44, S45, S49, S52. Flagships: S1 offline hallucination gate, S4 guardrail for agent-edited infrastructure, S15 credential-free IaC change forecast, S16 config key contract, S18 re-derivable compliance ledger.

### W6. Composition

Theme: documents and merges built only from proven parts.

| Order | Capability | First slice | Exit proof |
|---|---|---|---|
| 1 | C36 Estate documents | `dossier` from facts, sbom, inventory, check, cycles and resources, refusals listed. Entity documents stay experimental | Byte-equal regeneration from one archive digest. Every section carries coverage. No entity without source spans. |
| 2 | C28 Three-way splice | Align view for Go and Python with a refusal taxonomy, plus a merge-driver example | Zero merges that differ from the recorded resolution among cases it resolves. Refusal share published. Experimental until two releases clean. |

Unlocks 5: S8, S12, S28, S39, S40. Flagships: S39 self-assembling service catalog, S40 clean-room due diligence pack.

### Depth track. Dialect depth and admission (C3)

Runs beside every wave from the first day. It blocks no other capability's code, but a wave's use cases read ready per dialect, only where that dialect's cells are proven. The reason is measured: of 174 applicable ring 1 cells, 58 are proven, and every coverage, reachability and claim answer is unknown where a cell is open. `docs/design/language-bringup.md` holds the bands, the target profiles, the version cohorts, the effort per language and the harness that does the work. First slice: name the stoppers behind the zero reverse-completeness census and close the largest class, then a measured verdict for unmeasured dialects. New readers, such as text-serialized engine assets and shader includes, enter only by measured admission. Proof: the complete share per ecosystem reaches a numeric target the split row states before dispatch, on the pinned corpus, and a dialect level changes only with a filed reading. It deepens S7, S13, S21, S46 and S54.

## 7. Ranked capabilities

Columns from the data set. Effort and risk are 1 to 5. "Use cases served" counts use cases that need the capability directly or through a prerequisite. Reach sums their values. Priority is reach divided by effort plus risk. Rank orders by priority. Waves group the ranked order by layer, so each wave has one theme and one exit proof, and ranks interleave across neighbouring waves. The larger moves and their reasons: C1 (rank 24) to W0, because nothing reaches anyone without a tag. C2 (rank 12) to W1, because every later reader relies on the boundary. C20 (rank 21) and C21 (rank 17) to W2 with the identity work. C22 (rank 18) and C25 (rank 19) to W3 beside reachability. C14 (rank 26) to W3, because the data set counts 5 use cases for it while 9 of the unscored LV-X cases in 5.1 need it directly. C27 (rank 11) to W4 as the base of the change layer. C31 (rank 33) to W4, because C29's proof uses its mutants. C32 (rank 35) to W4, beside the git tree source C37 that feeds it. C12 (rank 20) to W5 with the other fact families.

Reach counts only fully enabled use cases, so it undervalues capabilities that deliver existing capability to new callers (C1, C8, C35). Those are placed by a delivery rule, not by priority: every existing verb reaches Go, CLI, JSON-RPC and MCP callers, and the npm and Python wrappers ship, by the end of W1. The same rule moves the harvest of existing code forward: the SARIF writer to W1, and the Go test-conservation core to W2 once its internal imports are split off.

| Rank | Id | Capability | Layer | Today | Effort | Risk | Use cases served | Reach | Priority | Wave | Needs first |
|---|---|---|---|---|---|---|---|---|---|---|---|
| 1 | C5 | Versioned fact-key catalog | facts | no | 3 | 2 | 42 | 174 | 34.8 | W1 | - |
| 2 | C7 | Provenance and read receipts | output | partial | 2 | 3 | 31 | 129 | 25.8 | W1 | - |
| 3 | C23 | Public composed graph builder | relate | partial | 4 | 3 | 37 | 153 | 21.86 | W1 | - |
| 4 | C6 | Coverage record: may absence be stated here | facts | partial | 4 | 4 | 41 | 171 | 21.38 | W1 | C5 |
| 5 | C9 | File and unit role facts | facts | partial | 3 | 3 | 31 | 127 | 21.17 | W2 | - |
| 6 | C4 | Lossless segmentation with lexical classes | read | partial | 3 | 3 | 29 | 119 | 19.83 | W2 | - |
| 7 | C18 | Stable symbol address | identity | partial | 3 | 3 | 26 | 106 | 17.67 | W2 | - |
| 8 | C19 | Fingerprints for every ring-1 dialect | identity | partial | 3 | 4 | 23 | 96 | 13.71 | W2 | - |
| 9 | C35 | Interchange writers | output | partial | 3 | 3 | 18 | 77 | 12.83 | W1 (SARIF, rows), W3 | C6, C7 |
| 10 | C26 | Sound reachability products | relate | partial | 4 | 4 | 25 | 102 | 12.75 | W3 | C6, C9, C23 |
| 11 | C27 | Universal structural delta | change | partial | 5 | 3 | 17 | 72 | 9 | W4 | C19, C23 |
| 12 | C2 | Hostile-input read boundary | read | mostly | 3 | 3 | 13 | 52 | 8.67 | W1 | - |
| 13 | C13 | Provider catalog intelligence | facts | partial | 3 | 4 | 13 | 58 | 8.29 | W4 | - |
| 14 | C8 | Session and batch runtime | distribute | no | 3 | 3 | 12 | 48 | 8 | W1 (serve, MCP), W3 (batch, overlays, result cache) | C7 |
| 15 | C15 | API surface facts | facts | partial | 4 | 3 | 13 | 56 | 8 | W4 | - |
| 16 | C17 | Policy-match and waiver facts | facts | no | 3 | 3 | 10 | 44 | 7.33 | W4 | C4 |
| 17 | C21 | Symbol lineage across trees | identity | partial | 2 | 2 | 7 | 27 | 6.75 | W2 | C18 |
| 18 | C22 | Cross-format link families | relate | partial | 4 | 3 | 11 | 45 | 6.43 | W3 | - |
| 19 | C25 | Occurrences and binding candidates | relate | partial | 4 | 3 | 11 | 44 | 6.29 | W3 | C4, C18 |
| 20 | C12 | Infrastructure value facts | facts | partial | 4 | 4 | 11 | 47 | 5.88 | W5 | - |
| 21 | C20 | Canonical package identity | identity | partial | 3 | 2 | 7 | 29 | 5.8 | W2 | - |
| 22 | C29 | Change hazard classes | change | partial | 4 | 3 | 8 | 37 | 5.29 | W2 (Go test conservation), W4 | C9, C13, C15, C17 |
| 23 | C33 | Three-valued claim checker | claim | partial | 4 | 4 | 8 | 34 | 4.25 | W2 (`cite`), W4 | C6, C18, C26 |
| 24 | C1 | Tagged release and pinned contract | distribute | partial | 3 | 3 | 6 | 24 | 4 | W0, W1 (contract, wrappers), W3 (wasm) | - |
| 25 | C30 | Edit receipt and precondition | change | partial | 3 | 2 | 4 | 18 | 3.6 | W4 | C4, C18 |
| 26 | C14 | Literal call-site argument facts | facts | no | 3 | 3 | 5 | 20 | 3.33 | W3 | C2 |
| 27 | C11 | Supply-chain and build-input facts | facts | partial | 4 | 3 | 5 | 22 | 3.14 | W5 | - |
| 28 | C16 | Package, lockfile and licence facts | facts | partial | 4 | 3 | 5 | 22 | 3.14 | W5 | - |
| 29 | C10 | Path-pattern engine with per-system semantics | facts | partial | 3 | 2 | 4 | 15 | 3 | W5 | - |
| 30 | C34 | Budgeted context-pack planner | output | partial | 3 | 2 | 3 | 13 | 2.6 | W5 | C18, C23 |
| 31 | C24 | Cross-family key joins | relate | no | 3 | 4 | 4 | 17 | 2.43 | W5 | C6, C14 |
| 32 | C3 | Dialect depth and admission | read | partial | 5 | 4 | 5 | 21 | 2.33 | track | - |
| 33 | C31 | Typed mutant generator | change | no | 3 | 3 | 4 | 14 | 2.33 | W4 | C5 |
| 34 | C36 | Composed estate documents | output | no | 3 | 3 | 3 | 14 | 2.33 | W6 | C6, C7, C23 |
| 35 | C32 | History walk and property-flip search | change | no | 3 | 2 | 3 | 11 | 2.2 | W4 | C7 |
| 36 | C28 | Three-way alignment and splice | change | no | 4 | 4 | 2 | 7 | 0.88 | W6 | C4, C18 |

Added after scoring. These carry no score and no rank. The effort and risk shown are the review's proposal, not data-set values, and the data set has no use case that needs them, so reach is not computed.

| Id | Capability | Layer | Today | Proposed effort | Proposed risk | Unscored use cases that need it | Wave | Needs first |
|---|---|---|---|---|---|---|---|---|
| C37 | Git tree source: verified read-only `fs.FS` over an object store | read | no | 3 | 3 | none directly. It feeds C32, S7 corpus mining and every history-paired proof | W3 | - |
| C38 | Command entry points as closed facts | facts | no | 3 | 3 | LV-X16 | W5 (may start after C9) | C9 |
| C39 | Agent configuration surface | facts | no | 3 | 3 | LV-X13 | W5 | C4 |
| C40 | Bring-up harness: a cell queue, briefs, a grader and a model-ladder runner (repository tooling, not a product surface) | read | partial | 2 | 2 | none directly. It pays for C3 and for every per-dialect column the waves add | W1 | - |
| C41 | Version cohorts: which releases of a language or tool a dialect is proven on, and which one a tree declares | identity | no | 3 | 3 | none directly. It feeds C6, C7 and C13 | W1 | - |

## 8. Risks

| Id | Risk | Response |
|---|---|---|
| LV-R1 | The coverage record turns into a second capability matrix | It cites the matrix cell and defines no parallel bar |
| LV-R2 | `vouched` stays rare because full reading of a family is unproven, so C24, C26 and C33 answer unknown most of the time | Publish the vouched share per family. The depth track targets the largest stopper class. Positive answers (matched, reached) ship value first |
| LV-R3 | Building ahead of consumers produces well-measured surfaces nobody calls | Experimental tier first. The two-release cut on correctness or cost is applied, not waived. Readiness probes show what can be built |
| LV-R4 | Promotion to stable on readings alone freezes designs no outside caller has tried | Two releases without a break before stable. Contract majors need a deprecated minor first |
| LV-R5 | Each new leaf spends closure budget | Measured in the bundle that adds it. Each new package joins the closure test with its own allowed set. `compose`, `supervise` and `gittree` are never imported by the door |
| LV-R6 | Formatters change more than whitespace, and any normalization change re-keys every fingerprint | Per-language normalizations declared in the contract. Version prefix on every fingerprint, and delta accepts old and new |
| LV-R7 | Sound "not affected" across dynamic languages may widen the superset to everything | Superset size published. Cut when it is not much smaller than the full set |
| LV-R8 | A wrong splice reaches a caller's history | Refusal bias, published refusal share, experimental tier |
| LV-R9 | Mutants built from the reader's own model share its blind spots | Every mutant-based reading is paired with a native oracle or held-out real history |
| LV-R10 | Sizing facts, call-site key names and byte fingerprints loosen the withheld-values law | Closed allowlists checked by the seeded-secret corpus, which also checks every emitted digest against the seeds. The threat model states each exception before it ships |
| LV-R11 | External standards, lockfile formats, CI platforms, provider catalogs, agent configuration formats and the MCP spec change often | Recorded oracle outputs in the gate. Maintenance cost recorded per family, and the cut rule applies |
| LV-R12 | The claim vocabulary drifts toward a query language | Closed combinators only (all, any, not, forall over a named set), no variables, no user joins, no recursion |
| LV-R13 | Linux CI goes red while macOS passes | The tag waits on Linux CI |
| LV-R14 | Grammars already run through wazero, so wasm-in-wasm is unproven | Separate slice with a go or no-go reading |
| LV-R15 | The ranking comes from model judges and critics, not outside use | Readings decide keep or cut. Scores only order the work |
| LV-R16 | Gate time and maintenance load grow with 41 capabilities, each with oracle corpora on Linux CI | A per-capability gate-time budget recorded at admission. Recorded oracle outputs instead of live oracle tools. The cut rule counts gate cost |
| LV-R17 | A git packfile or a large archive is hostile input (zlib bombs, deep delta chains) | Limits on object size and delta depth, and untrusted repositories read through the supervisor |

## 9. What we refuse

| Id | Refused | Why |
|---|---|---|
| LV-N1 | A query language, optimizer or index | SQL, jq, Rego and CUE exist. Rows plus recursive recipes answer closures (ADR-116, ADR-093) |
| LV-N2 | Policy engine, rule corpus, severity, baselines | Feed, never judge (ADR-112) |
| LV-N3 | Verdict statuses: VEX `not_affected`, "requirement met", pass or fail, risk scores | These are judgements. The library emits the evidence, and the claim kernel returns holds, violated or unknown per check |
| LV-N4 | Resolvers, toolchain runs, plans, provider code, network, git binaries | Determinism without execution |
| LV-N5 | A persisted or cross-snapshot index, a daemon, a hosted service | The product owns those |
| LV-N6 | Language-server protocol, document sync, push diagnostics, completion | Kept IDE non-goal. Editors get structure through `serve`, and plugin authors map its answers and overlays to their editor's protocol |
| LV-N7 | A model at any site | Law L3. Consumers may put a model on top |
| LV-N8 | Value reads by default, writes outside the caller's cache directory | Law L2, I69 |
| LV-N9 | Rule-driven rewriting | Splice and receipts are pure functions that return bytes or plans and never write files |
| LV-N10 | Runtime plugin loading, wasm plugins | Loaded code voids determinism and the hostile-input boundary |
| LV-N11 | Model tokenizers for budgets | Tables change per model and cost closure. Byte and line budgets, callers convert |
| LV-N12 | Node, npm, npx or pip in build, gate or CI | Wrappers are assembled by a Go release tool and published through the registry's HTTP API or a manual owner step |

## 10. Decisions

ADR-121, landing with this document, carries these, each with its Revisit when. Its clause map lists every clause amended.

| Id | Decision | Changes | Revisit when |
|---|---|---|---|
| LV-D1 | Capability is built ahead of named consumers under the admission and cut rule of 3.3. A use case reads Ready only when its probe passes. The fact-registry additions are named in ADR-121 | P20 for the library. Vision 46 §7 clause 5. ADR-115 clauses 1 to 3. ADR-116 decision 4 and its "unused for one release" trigger. ADR-112 decisions 3 and 4. ADR-099 decision 12 and its Consequences. F97 and F99 for the library. ADR-092's 2027-05-04 outside-importer revisit, G50's kill and the Vision 46 sunset anchor. The consumer clauses in the revisits of ADR-114, ADR-115, ADR-118 and ADR-119 | Two consecutive releases cut more capabilities than they keep |
| LV-D2 | Build order is the release first, then dependency, then priority, with delivery of every existing verb to every caller by the end of W1 | The first uplift plan's order and held list | A wave's exit proof fails twice |
| LV-D3 | Library work proceeds in the wave order above. ADR-116's pause on HLP-1 to HLP-4 was lifted on 2026-11-23, and no other library program is paused | Order only | Gate or CI capacity cannot carry a wave beside product work |
| LV-D4 | F100 is built as `supervise.Supervised`, which fails closed when its re-exec hook is missing and no pinned binary is given. The plain Reader still starts no process | F100, the read guarantee's last sentence | The re-exec hook cannot be made to work on a supported platform |
| LV-D5 | `serve` with in-memory overlays and a stdio MCP mode generated from the tool table, in `pkg/lang/supervise`. One base tree and its overlays per session, no persistence. "MCP" in I69 means `internal/mcp`, and no package the door imports may hold the MCP mode | I69, ADR-116's library MCP refusal and in-memory index alternative | MCP spec churn costs more than one change per release |
| LV-D6 | `pkg/depgraph` and `compose` enter the surface as provisional at the first library tag | "Outside until DEP-P1b" | An embedder reports a break the provisional tier did not announce |
| LV-D7 | Three contract tiers, stable after a reading at bar and two releases without a break. Contract version separate from module version. Envelope fields added beside today's top-level fields. Go packages declare their tier in the package doc and API snapshot, experimental ones under `x/` | Consumer-gated promotion | A stable surface needs a contract major within a year of promotion |
| LV-D8 | Typed three-valued claims live in the library, structural kinds only. OQ3 answered yes: the kernel joins them in `pkg/lang/claim`, which imports only `pkg/lang`, `iac` and `coverage` and returns holds, violated or unknown per check. No `requirement-met` kind | ADR-092 decision 10, ADR-063 O11, ADR-099 decisions 7 and 12, ADR-112 decision 3 | A recipe the kit needs cannot be expressed in SQL over rows within a stated cost, or claim data needs variables |
| LV-D9 | The non-goal "no transformation or migration engine" means rule-driven rewriting. Splice and receipts are allowed as pure functions. `serve` is not an IDE language service | Non-goal readings, as ADR-071 read it for readouts and ADR-044 decision 1 states | A splice result is committed wrong by a caller and traced to the library |
| LV-D10 | Held unchanged: one module, the T19 closure rule, no IDE services, ADR-114 per-file unknowns, no query language, ADR-112 decision 7 on market absence | none | the first stable contract major (one module) |
| LV-D11 | A Go release tool may assemble npm and Python wrappers around the static binaries, with a launcher of at most 50 lines and generated type declarations. Publication uses the registry's HTTP API or a manual owner step outside CI. First registry publication is an owner release step | The Node non-goal's carve-out | A wrapper needs Node or pip in build, gate or CI |
| LV-D12 | T-IaC and OQ15 gate product delivery only. Library computation no longer waits on them or on "a consumer asks" | Library roadmap §7, vision 46 OQ15 | none beyond LV-D1 |
| LV-D13 | Values stay withheld: slot values, sizing included, only under `WithValues` from a closed allowlist and never to the product. Call-table key names are names. A digest only for a file, a tree or a span holding no withheld scalar | Restates ADR-092 decision 7 | One leaked seeded secret or one guessable digest |
| LV-D14 | A census share below 20 percent no longer blocks a joiner whose precision bar passes. It ships partial with the share first | ADR-118 LX-D2 (T18) | none beyond LV-D1 |
| LV-D15 | Depth is worked from the first day in bands with target profiles, through a harness built in W1, instead of beside the waves without order | The depth track's place | Lanes on roadmap rows wait on capacity the harness holds |
| LV-D16 | Support is stated per version cohort. A file that declares a version newer than the newest proven cohort reads partial with a ground, never whole | Levels stated without a version | A dialect needs semantics per patch release |
| LV-D17 | Breadth before polish. A row lands when its own proof passes, marked experimental. Corpus readings, more dialects and smaller review notes of a wave are done in one tuning pass once its rows are in place | Readings in the same row as the code | A tuning pass finds that more than one row in four needs a redesign |

## Decision models

None applies inside the library. Every record is computed from bytes and graded by oracles, and law L3 bars a model at any site, so provider `none` is the whole path and there is nothing to opt out of. Typed questions a consumer might put to a model (narrating an onboarding map, ranking review comments) sit on top of the library's output in the consumer, never in it. The measurement that proves no model entered is the byte-equality reading of C7: equal inputs and an equal reader give byte-equal outputs across runs and machines.
