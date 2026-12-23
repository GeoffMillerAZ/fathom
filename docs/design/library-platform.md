# Target state: the standalone understanding library

Status: Accepted for build (2026-12-23, ADR-121). `check` is a `fathom-lang` verb with no package. `pkg/depgraph/key.go` hashes cache inputs and is not a symbol-key grammar.

Position. The library is an offline structural reader. It turns bytes into closed, deterministic facts, and every answer states where it stops. The target state keeps the four laws (gaps are values, positions not payloads, determinism without execution, feed and never judge). It adds what lets many unrelated tools build on it for years: one identity scheme, one coverage record, layered packages behind enforced import directions, tiered contracts, and a session runtime usable from any language. Two corrections to the brief. pkg/lang/check does not exist, since check is a fathom-lang verb. And depgraph's key.go hashes cache inputs (InputKey). It is not a symbol-key grammar. Symbol keys today are lang.Symbol.Key (Package.Name, not unique per file) and the CLI-private node IDs `s:<path>#<key>` and `x:<import>` in cmd/fathom-lang/graph.go.

1. Layers and package boundaries

Eight layers, each a package or a small set. Imports point only downward, and a family import test enforces that with seeded forbidden edges (ADR-113 d6).

- Read: pkg/lang (Reader, Result, dialects, packs, redaction, fingerprints), pkg/lang/cue, pkg/lang/iac, pkg/lang/deps. Bytes in, per-file facts out.
- Identity: address grammar, fingerprint normalization and package refs. These live in pkg/lang as pure functions, because the closure budget has zero headroom and these need no new imports.
- Coverage and catalog: a new standard-library-only leaf, pkg/lang/coverage, plus the generated fact-key catalog embedded as data. The T19 rule raises the budget by one.
- Views: pkg/lang/view, holding the per-file and per-tree pure views (at, outline, window, segment, rows, occurrences, fileclass).
- Relate: pkg/depgraph (engine) and a new pkg/depgraph/compose. compose receives the 960 lines of graph.go plus rollup and links stitching, so the CLI becomes compose's first caller rather than its only home.
- Change: a new pkg/lang/change. delta, treedelta and review move out of view, and lineage, receipts, hazards, alignment and mutants join them. view is already the widest package, and change composes view with compose, so it cannot sit inside view without a cycle.
- Claim: a new pkg/lang/claim, holding the three-valued claim checker and the caller-driven check kernel (HZ-13 onward).
- Export and supervision: pkg/lang/export (SARIF, CycloneDX/VEX, in-toto, SQL DDL, DOT, all standard library only) and pkg/lang/supervise (supervisor, batch sharding, serve protocol). Only binaries and embedders that choose the process boundary import supervise.

cmd/fathom-lang becomes a thin verb table, with flags in and package calls out. That gives every verb a Go twin. Today graph, rollup, review, sbom and sqlkit logic exist only in package main, which breaks the promise that a Go embedder gets what the binary gets. Every new package is counted against LL-M1 in the bundle that adds it, with its measured stripped size appended to the closure reading.

2. Data model and identity

Four record kinds carry everything: Fact, Arc, Coverage and Claim. Each has one Go struct, one nested JSON projection and one row projection, all generated from the same definitions so they cannot drift. Every position uses the T21 authored range: zero-based byte offsets, one-based lines and UTF-8 byte columns, exclusive end.

Identity is layered so that facts from different files, repositories and versions join on exact strings, never on heuristics.

- Reader identity: library version, binary digest, capability-matrix digest, catalog digest and the options digest. The output is a pure function of (input bytes, reader identity). That makes it the cache key, the provenance header (C7) and the reproducibility claim.
- Tree identity: a framed SHA-256 over sorted (path, mode, content digest) of an fs.FS. A snapshot is named by its digest, never by a commit, which stays caller-asserted as `deps -tree` already does.
- Root identity: a caller-declared root name, never a filesystem path (ADR-011, ADR-114 conformance). Multi-root runs key everything by root name. Cross-root arcs exist only where both sides declare the same package identity exactly.
- File identity: (root, repository-relative slash path), with content digest attached.
- Symbol address (C18): `<path>#<qualified-name>[~<disambiguator>]`, with `%` and `#` escaped as graph.go already does. The disambiguator is the signature fingerprint prefix first and the ordinal among equals second, so inserting an unrelated duplicate elsewhere does not renumber. Addresses are location identities. They are deliberately not stable across moves. Lineage records (C21) bridge versions, using body fingerprints as a location-free content identity.
- Package identity (C20): purl for external targets, where a pin or lockfile proves it, and `unit:<ecosystem>:<root>/<unit-path>` for in-tree units. Where the import-to-distribution mapping is unmeasured (Python), the ref is absent and the gap is recorded, never guessed.
- Graph node IDs: the prefixes f:, d:, s: and x: (x: becomes purl when known) become a published grammar with a compatibility test. They stop being opaque strings private to the CLI.
- Fact keys: the catalog (C5) defines key templates (`kustomize.resources[].path`) separately from instance keys (`kustomize.resources.0.path`), so joins across versions use the template plus the subject address, never a positional index.

Values never become identity. Digests are emitted for files, bodies and trees, never for individual withheld scalars, because the digest of a low-entropy secret can be brute-forced. That is a sharpening of law 2 and is stated in the threat model (C2).

3. How incompleteness travels

Today gaps appear in at least nine shapes: Skipped, Incomplete, Stop, SyntaxErrorCount, free-text Notes, deps Unknowns with codes, FileDeps Complete and CompleteKinds, Digraph Stop with Outward, Reach Complete, tree_complete and Stoppers, and iac's unknown class. They all stay, since they are compatibility surface. Each is then projected into one Coverage record per (scope, fact family). The scope is a file, a unit or a tree. The state is vouched, partial or unvouched, the grounds are drawn from a closed code set, and each ground is classed may-hide or cannot-hide, generalizing Outward. Notes gain a closed code beside the text, because a free-text gap cannot be composed.

Composition rule: every operator's output coverage is the meet of the coverage of everything in its read set. No join, union or second source ever raises it, which mirrors I77. A delta is vouched for a family only when both trees are. An affected set is exact only when every reverse-path stopper is cannot-hide. A key join may say read nowhere only when every reader dialect for that key is vouched. Every operator carries a property test: delete a seeded arc or fact from an input marked vouched, and either the answer changes or the coverage drops. One false vouched demotes that family to unvouched until a new reading.

Coverage crosses formats intact. In SARIF, unknown becomes result kind "open". CycloneDX carries it as composition aggregates. In rows it is a coverage row kind that every negative recipe must join. In in-toto it travels in the predicate. Forward compatibility: closed sets grow, so a consumer must read any unrecognized code as the weakest state (may-hide, unvouched). That rule is written into the contract.

4. Contracts, versioning and stability

There are three tiers, and each schema declares its tier inside itself and in the catalog.
- Stable: frozen field names and closed sets that only grow. Additive changes only within a contract major. Removal needs a contract major plus one minor of deprecation marked in the schema.
- Provisional: may change in a minor release, with a change note.
- Experimental: emitted only behind an explicit flag.

A surface is promoted to stable when it has a filed correctness reading at its bar and has gone two releases without a break. It no longer waits for a consumer. The contract version is separate from the module version, because one module (ADR-070, ADR-092 d3) ties the module's semver to the product. The written promise plus schema-compat tests between tags (C1) is what consumers rely on. pkg/depgraph and its compose layer enter the surface at the provisional tier on the first library tag, and InputKey keeps its byte compatibility.

Every binary output uses one envelope: schema id, schema_version, tier, provenance header, coverage, then payload. Streams use JSON Lines with a header row and a footer row carrying counts and digests, so a truncated stream is detectable. Schemas stay embedded and printable (`fathom-lang schema <verb>`), and a published copy is test-held.

5. Consumption from other languages

Four paths share one contract.
- One-shot verbs (exist today).
- `fathom-lang serve` (C8): JSON-RPC 2.0 over stdio. The method names are the verbs, every request names a tree snapshot, answers are byte-equal to the one-shot verbs, and a `describe` method returns the tool table already in examples/lang/agenttools. An MCP binding is a mode of serve, stdio only, generated from the same table.
- Batch over tarballs, fs.FS or multiple roots, with stable sharding and resumable output.
- A WASI target, which documents its weaker guarantee: memory is capped per instance, but there is no killable process unless the host provides one.

npm and Python packages wrap the static binaries. A Go release tool assembles them as tarballs and wheels, so the build, gate and CI still run no Node or pip, and that non-goal holds. TypeScript and Python types are generated from the schemas and golden-tested. They are not compiled by tsc in CI, and that gap is stated.

6. Query and composition

The refusal of a query language stands (ADR-116 d1, ADR-093 d5). A language would make the library own join semantics, an optimizer and an index. Consumers already have SQL, jq, Rego and CUE, and the rows export plus recursive-CTE recipes already answers the closure questions (LX-49 grades it).

There is one honest weakness. Open-world SQL turns missing rows into "no": a `NOT EXISTS` over facts launders unvouched absence into a confident negative. The design closes it three ways. First, coverage rows ship in every row export. Second, the recipe kit has a test that fails any negative recipe that does not join coverage. Third, negative claims have one sanctioned path, the claim checker (C33). Claims compose only through a closed Kleene combinator set (all, any, not, forall-over-a-named-set) expressed as data. That means no variables, no user-defined joins and no recursion, and that line is the boundary. Revisit when a recipe the kit needs cannot be expressed in SQL over rows within a stated cost, or when claim data needs variables.

7. Extension without forking

Existing hooks stay: data packs (WithDialects), Go extractors (WithExtractor), deps resolvers, declared edges and explicit TrustUnmeasured. New hooks:
- Pack-declared fact families under an `x.<namespace>.` prefix. They can never claim a built-in key, and they enter the catalog as unmeasured.
- Pack-declared call tables for literal argument facts (C14).
- Pack-declared link families and mutation operators.
- Analyses built on compose and coverage. The coverage algebra helpers are exported, so a third-party analysis produces Coverage by the same rules as a built-in one.

Every extension carries level unmeasured and partial coverage until the author runs the conformance kits (langtest, depstest, depgraph/conformance and a new coverage conformance) and supplies a reading. The Reader then reports that reading's digest. Code extensions are compiled in Go only, with no runtime plugin loading and no wasm plugins, because loaded code would void both determinism and the hostile-input boundary. Non-Go authors extend through pack data.

8. Performance, incremental reads and memory safety

Costs scale with change size (P19). Per-file results are cached by (content digest, reader identity) in the existing cache, which writes only under a cache directory the caller gives (I69). Tree views recompute from cached per-file facts, and the composed graph rebuilds from the digest set that changed. A history walk (C32) therefore reads each distinct blob once and publishes a hit rate. Parallel reads merge in sorted order, so concurrency never changes output.

For embedders, the in-process Reader keeps its hard deadline, its abandon-and-busy rule and its Limits. It is documented as safe against slow input but not against hostile input. Hostile input goes through supervise.Supervised. That promotes F100: the opt-in type re-execs a supervisor entry point (a one-line hook in the embedder's main, or a path to a shipped fathom-lang). The plain Reader still starts no process. Budgets (per-file memory, per-tree bytes, queries per second warm, files per minute in batch with a bomb mix) are baselined, frozen and re-read before they are advertised.

9. What stays out

No query language, policy engine, rule corpus, severity or baselines (these stay with consumers, per ADR-112 d2). No resolver, toolchain run, plan, provider code or network. No persisted or cross-snapshot index and no daemon (product). No language-server protocol, no document sync, no push diagnostics, no completion. No model at any site, and provider none is the whole path. No value reads by default. No file writes except the cache. No rule-driven rewriting. No hosted service.

10. Decisions and non-goals this changes

- P20, ADR-115 clauses 1 and 2, F99 "do not build" and ADR-112 d4. The owner directs capability ahead of consumers. Admission becomes a filed correctness reading against a native oracle or seeded mutants, plus a first use wired into the CLI or a CI-tested cookbook recipe. Use counts are still recorded but no longer cut anything. The cut condition becomes a reading below its bar for two releases, or a maintenance cost recorded in a decision. Reason: consumers cannot build against capability that does not exist, and measured correctness keeps breadth honest without demand.
- ADR-092 Revisit "no outside importer by 2027-05-04, stop adding surface", and ADR-116's "unused for one release" trigger. Lifted for the same reason.
- F100. Promoted to build (supervise.Supervised). Reason: hostile input is a core use, not an edge case. The plain Reader's no-process rule holds.
- ADR-116, library MCP refusal. Changed to a stdio MCP mode of serve, generated from the tool table. Reason: agents are the largest consumer class in the thesis, and the mapping is mechanical. The in-memory index alternative is adopted narrowly: one session, one tree digest, no persistence. The product keeps the indexed, cross-repository surface.
- Compatibility surface note "depgraph outside until DEP-P1b". Changed to provisional at the first library tag. Reason: Go embedders need the graph now, and the CI-kit switch is unrelated.
- ADR-092 d10 and ADR-063 O11. Already narrowed by ADR-112 for the kernel. This design extends the narrowing to typed three-valued claims. Rule content stays out.
- Non-goal "no transformation or migration engine". Read as rule-driven rewriting. Three-way splice (C28) and edit receipts (C30) are pure functions over the caller's own bytes and changes. They return bytes or plans, never write files and never author a change, in the same way ADR-071 read the non-goal for readouts. ADR-119 LU-D9 holds.
- Held unchanged: one module (ADR-070/092, revisited at the first stable contract major), the closure budget rule (T19), no Node in build, gate or CI, no IDE services, I69 and ADR-114's per-file unknowns.

Build order follows dependency: tag and contract (C1, C2), catalog and coverage (C5, C6, C7), identity in every ring-1 language (C18 to C21), open graph and joins (C22 to C26), then change, claim and output (C27 to C36). Each step ships only with its reading.

Risks. R1: coverage turns into a second capability matrix. It cites the matrix and defines no parallel bar. R2: each new leaf spends closure budget. R3: building without consumers can produce well-measured surfaces nobody calls, so the two-release cut on correctness and cost must actually be applied. R4: promoting surfaces to stable on the strength of readings alone freezes designs that no outside caller has tested. The experimental tier exists to absorb that.

## Decision models

None applies. Every record is computed from bytes and graded by oracles.
