# Library use cases

Status: Accepted for build on owner direction of 2026-12-02.
Decision: [ADR-119](../../ADR.md#adr-119-bounded-standalone-views-for-library-use-cases-2026-12-02).
Plan: [library excellence](../plans/library-excellence.md#use-case-wave).
Companion: [library excellence](library-excellence.md).
Reserved IDs: LX-40 to LX-63, LX-4a, LX-4b, LX-4c, LX-40a, LX-40b, LX-40c, LX-40d, LX-54b, LX-55a, LX-55b, LX-5b, LX-R18 to LX-R31, LX-R32, LX-R33, LX-R34, LX-R35, LX-R36, LX-R37, LX-41r, LX-65, LX-43a, LX-43b, LX-66 to LX-70, LX-69a to LX-69e, LX-67f, LX-69g, LX-70f, LX-43e, LX-3t, U19, LX-R38, LX-R39, LX-R40, and ADR-119.

## 1. Owner direction

Keep building the standalone library until it carries the features that useful tools built on such a package
need. Named: dependency mappers including transitive ones, policy-as-code tools, querying code and its
relationships where that is possible and useful, and code review. Consider further use cases, then build what
they need in the architect's order.

## 2. Intent that applies

- I69, ADR-092: the door needs no store, daemon, index, git or network. Trigger fired: a consumer asks for
  another capability (the owner asks, class attested, unseen).
- ADR-116: helpers and a row export, not a query language, not an MCP server, not an index. It stands. Its revisit
  condition (a consumer needs matches joined to facts that the row export cannot express) has not fired: every
  relationship question in section 4 is a join or a recursive query over rows. This wave makes that true in
  practice instead of adding a language.
- ADR-114: soundness by disclosure. LX-D5: tree mode is stateless, bounded and discloses what it skipped. LX-D7: a
  ceiling is a valid outcome.
- This wave promotes LX-R2, LX-R6 and LX-R10 on owner direction. LX-R2 builds on LX-10 and the
  delivery of LX-4a. LX-R6 starts from the exact LX-5a delta when it lands. LX-R10 builds on the landed source
  facts and inventory from LX-20, LX-21, LX-26 and LX-27. The candidate views keep their measured bars.
- Not promoted: data flow (LX-R9), unused-symbol verdicts (LX-R8), a pattern verb (LX-R5). Reasons unchanged.

## 3. Decisions

- LU-D1 The library ships facts and pure views over them. It does not ship a policy engine, a query language, a
  vulnerability database or a graph database. For each of those it ships the input the existing tools take, in
  their format, proven by running a pinned copy of the tool in the test. Open Policy Agent and Conftest for
  policy, SQLite and DuckDB for queries, CycloneDX consumers for package risk, Graphviz for pictures. LX-40 proves DOT with a golden and grammar test.
- LU-D2 Graph views are generic over edge kinds: dependency edges, links, and declared order edges such as a
  workflow job's `needs`. They are stateless and bounded like every tree view.
- LU-D3 Incompleteness travels with the answer. A closure, an impact set or a path is `complete` only when every
  file it reached was read complete with no unknown. Otherwise the answer names the files that stop it and the
  unknown codes, and a consumer may treat the set as a lower bound, never as the whole.
  Amended 2026-12-02 (ruling F17). For a reverse closure the files that stop it are outside the set: every file
  in the tree with an unknown that may name a tree file, and every file skipped or unread. Unknown codes are
  classed once, in a checked-in table, as "may name a tree file" or "cannot", with the reason per code. A dependency
  edge that resolves to a directory (a Go package import) ends at the directory node, which carries
  `directory-dependency` classed as able to name a tree file (forward it hides the arcs to its files, reverse it
  may name any file under it), so the answer is incomplete and says so.
  F18 classed `external-unpinned` as able to name a tree file because JavaScript could emit it for a
  same-tree workspace package. LX-61 now makes the JavaScript package resolver prove package absence, so a
  same-tree workspace package gets a typed refusal (`unresolved-alias`) and `external-unpinned` keeps class may
  until every emitter proves absence. A code can enter the cannot class only when every emitter proves
  absence. The workspace control tests the typed refusal and the incomplete reverse closure. `outside-tree`
  is public with no graph producer yet: it is classed may, and LX-40d decides its class under its proof contract.
  Completeness at a bound (rulings F2, K213, K214). Going forward, a stopper at a seed or at the depth limit keeps
  the answer incomplete. A path answer that found a path is incomplete when a stopper sits on the target or on a node
  nearer the start than the path is long, and one that found none is incomplete when a stopper sits on any node
  reachable from the start.
  Amended 2026-12-03 (F59). With reverse depth D, a reached node at known distance at least two also
  stops the answer if it may name a tree node and an unreached node reaches it along selected arcs in
  at most D−1 steps. A hidden edge to a seed could put that unreached node inside the bound. Report the
  stopper and its known distance. Every reported distance is the shortest known path and an upper bound
  on the true distance. F17 still governs unbounded reverse. A wider conservative stop requires a reading
  of the additional closures it withholds. LX-40b, LX-40d, LX-42, LX-43a and LX-43b use the same bounded rule.
  When a reverse answer reads complete, membership is exact.
- LU-D4 Every verdict-shaped answer has three values: yes, no, unknown. A value class of `expression` or
  `unknown` never satisfies a rule and never violates one.
- LU-D5 A candidate names its strategy and carries that strategy's measured precision for the language. A
  strategy that misses its bar for a language is withheld for that language. The first bundle of an
  undelivered row carries exact matches, plain forms or closed admissions. Candidates, hints, inference
  and attribution are separate later bundles. This applies to LX-42, LX-43, LX-45, LX-46, LX-47, LX-49, LX-54
  and LX-55. Lanes that find mixed scope split before building without escalation. Candidate deliverables
  retain their evidence bars. Shared limits, supervision and cancellation are tested in their owning row.
- LU-D6 The library reads no git. A change is two trees, each an `fs.FS` or a directory. The cookbook shows how
  to produce the old tree.
- LU-D7 LX-D1's closed lists grow by ADR-119. New fact capabilities: `fileclass`, `fingerprint`, `unit`. New views: `occurrences`, `pathrefs`, `closure`, `cycles`,
  `paths`, `rollup`, `treedelta`, `review`, `neighbors`, `facts`, `sbom`. New output forms on existing verbs:
  `rows -ddl`, `closure -format dot`.
  `unit` grades per-dialect file membership against native listings. The Go bundle covers packages,
  test units and modules. `rollup` needs `read`, `deps` and `unit`. Ring 1 membership is unmeasured debt
  until the applicable reader or LX-41 closes it as recorded in ADR-119.
- LU-D8 Every new view enters the capability matrix with its needs, and its state per dialect is computed from
  them, as LX-D2 says. A view runs on a tree that mixes dialects and reports, per file, when a needed capability
  is not proven for that file's dialect.
- LU-D9 Refactoring (added 2026-12-02 on the owner's question). The library plans a refactor and verifies it. It
  never edits a file. A plan is positions: file, line, column range and role of every site, each with its
  strategy. The caller's editor, language server or rewrite tool applies it. After the edit, the library states
  which structural properties held: the same symbols modulo the rename or move, the same signatures, the same
  dependency edges modulo the renamed nodes, no new syntax error, no change in external inputs. It never says
  that behavior is preserved. For a rename inside one typed language a language server is the better planner,
  and the cookbook says so. The library's own ground is what no language server covers: all nine languages and
  the tool formats in one pass, sites outside code (paths and names written in Dockerfiles, Compose files,
  workflows, manifests), and a check after the edit that needs no build.

  F46 amendment (2026-12-02). Equal fingerprints support `tokens-equal` on a pair of
  the same Kind. Const specs in a parenthesized group using `iota` or an implicit repeat,
  and declarations with attached directives, build constraints or cgo preambles, read
  `unknown` until LX-54b supplies context. A change of Kind reads `unknown`. A file
  with repeated keys needs identity evidence beyond Key. The duplicate-body query states
  a minimum token count and returns candidates with their counts.

## 4. Use cases and what each needs

Certainty: A = the need is established by tools people already run, B = argued from how such tools work, C =
plausible and unproven. Value and risk on the owner's 1 to 5 scale. Risk is the risk of a wrong or misleading
answer, not build risk.

| Id | Use case | Value | Risk | Certainty | Needs | Rows |
|---|---|---|---|---|---|---|
| U1 | Dependency map of a repository, direct and transitive, with cycles and "why does A reach B" | 5 | 2 | A | dependency edges per language, closure, cycles, paths, module rollup | LX-13 to LX-16, LX-40, LX-40c, LX-41 |
| U2 | Change impact: what a change can reach, which tests to run, which build targets are affected | 5 | 2 | A | reverse closure with incompleteness, file classes, tree delta | LX-40, LX-42, LX-44 |
| U3 | Code review support: what changed by symbol, what it touches, what got less safe | 5 | 2 | A | delta, check, tree delta, impact, pin-class changes, API surface candidates | LX-3, LX-5a, LX-42, LX-43 |
| U4 | Policy as code over infrastructure and pipelines (pinned images, least privilege, forbidden settings) | 5 | 2 | A | resource reads with value classes for every ring 1 tool, inventory, one policy input document, three-valued helpers | LX-27, LX-32a, LX-46, LX-32b |
| U5 | Architecture rules over code: layering, forbidden imports, no cycles | 4 | 2 | A | boundaries (exists), cycles, rollup | LX-40, LX-41 |
| U6 | Supply chain: what external things this repository pulls and how firmly each is pinned, as a standard bill of materials | 5 | 2 | A | inventory, language package pins, CycloneDX export, package graph where a lockfile writes it | LX-27, LX-47, LX-48 |
| U7 | Querying code and relationships with SQL: who references this name, what imports that package, fan-in, largest symbols | 4 | 2 | A | relationship rows, a load script, tested queries | HLP-15, LX-49 |
| U8 | Name neighborhood for agents and reviewers: likely callers and callees of a symbol without a typed index | 4 | 3 | B | call-site lines, tree find, dependency edges to scope candidates | LX-4a, LX-10, LX-45 |
| U9 | Infrastructure blast radius: what depends on this resource, variable or module | 4 | 2 | B | resource reference graph, closure | LX-25a, LX-50 |
| U10 | Deployment topology: source directory to Dockerfile to image to the workload that runs it | 4 | 3 | B | cross-family links by image and path | LX-51 |
| U11 | Agent context: syntax check after an edit, skeleton, windowed read, enriched search hits | 4 | 1 | A (external measurements, unreproduced here) | check, outline, window, annotate, find | LX-3, LX-4a, LX-4b, LX-6 |
| U12 | Upgrade planning: where a package or an API name is used | 4 | 2 | B | external dependency edges by package, rows | HLP-15, LX-49 |
| U13 | Review routing: who owns what a change touches | 3 | 2 | B | code owners file reader joined to the impact set | LX-R19 |
| U14 | Configuration keys: an environment variable the code reads against where it is declared | 4 | 3 | C | literal call arguments per language, cross-family join | LX-R20 |
| U15 | Documentation and onboarding: API skeleton with doc comments | 3 | 1 | B | doc spans, outline | LX-6 |
| U16 | Complexity and hot-spot reports | 3 | 2 | C | per-function branch counts | LX-R4 |
| U17 | Licence and marker audit | 2 | 1 | B | header and marker facts | LX-R12 |
| U18 | Refactoring: find what to refactor, plan a rename or a file move, verify the edit stayed structural | 5 | 3 | A for the need, B for the cross-format plan | symbol fingerprints, identifier and path occurrences with columns, tree delta with move and rename detection, cycles, fan-in | LX-40, LX-42, LX-43, LX-49, LX-54, LX-55 |
| U19 | Minimal vendoring | 4 | 2 | B | deps, closure, units, path references | LX-66, LX-67, LX-68, LX-69, LX-70 |

## 5. Rows (all selected unless marked census)

Shared bars for every row: determinism at one and at four workers, hard limits disclosed, no file text in any
output beyond what the Result carries, existing outputs byte-identical, a schema for each new JSON form, a
matrix entry, a cookbook recipe handed to LX-7. For LX-50, LX-51 and every other joiner, use the T18
coverage census before the first build. Count the share of pinned sites decidable by the admitted plain
forms without writing the joiner. Since ADR-121 a share below 20 percent no longer blocks a joiner whose precision bar
passes: it ships with the matrix cell partial and the share leading its reading.

| Row | What | V / E / R | Bar, fixed now |
|---|---|---|---|
| LX-40a | Shared matrix: any-of inputs, view evidence and view debt (F22). Ships ahead of graph views. | — | Group state, cap monotonicity, independent fact debt and the F22 graph cells. |
| LX-40b | Exact Go package members in forward import and embed closure (F125). | 5 / 2 / 2 | Expand a proven unconditional directory to its direct regular non-test members. Conditional and refused directories keep their stopper. |
| LX-40 | Graph views `closure`, `cycles`, `paths`. Census `pkg/depgraph` first and extend it, do not build a second graph package. `closure PATH... [-reverse] [-depth N] [-kinds deps,links]` gives the reached set with LU-D3 completeness. `cycles` gives strongly connected components. `paths A B` gives one shortest path with the source line of each edge. `-format dot` on closure. | 5 / 2 / 2 | Agreement with a naive reference on 10,000 generated graphs including cycles and unknowns. A closure through a file with an unknown never reads complete. For every file read complete on the pinned Go, Python and TypeScript dependency corpora, the reported forward closure is a subset of the native closure plus residue in preregistered classes. The opt-in reading opens with the complete-closure share per language and ranks stoppers by closures stopped and closures stopped by that code alone. DOT has a golden and a grammar test. |
| LX-40c | Reading only over Compose, GitHub Actions and Kustomize link arcs. T22 ends the duplicate LX-31 pilot. | 4 / 2 / 2 | Reuse the same frozen 322, 380 and 446-file pools and native receipts. A complete closure is a subset of native plus preregistered residue and equal on closure-complete files. Report complete share first. |
| LX-40d | Consume edge-kind completeness, then add separate tree completeness and stoppers in both directions, after LX-40 and LX-58 reach main. | 5 / 2 / 2 | Report the tree-complete share first. Every tree-complete closure equals the pinned native tree-file closure per language. |
| LX-41 | `rollup`: file edges to units with `unit` membership, edge counts and written external pins. Bundle 1 is Go packages, Go test units, Go modules, file units and arithmetic. | 4 / 2 / 2 | Membership agrees with native listings for Go, Python, JavaScript and TypeScript and uses location for Helm charts under `Chart.yaml`. Report each file without a known unit separately. Gate bundle 1 on C1 and run K1, K2 and K4. K3 has no untrusted population. Publish C2 as the lower bound until LX-41r. |
| LX-41r | Go reader test-file charge after GOD-4. | Unrated | Imports exclude a target package's `_test.go` files. Measure the output change independently of the rollup. |
| LX-42 | `treedelta OLD NEW`: the first bundle reports files added, removed, changed and moved on exact identical content. Later layers compare per-file `delta` after rebuilt LX-5a, dependency edges, links, inventory pin classes and resource classes. | 5 / 3 / 2 | On 200 pinned commit pairs changed paths agree with `git diff --name-status`. The later per-file report equals `delta` on the two blobs. Fixtures for every inventory family prove the output reports pin-class weakening (digest to tag or exact to range). |
| LX-43 | `review OLD NEW`: compose the exact and reverse-reach sections under F54. | 5 / 3 / 2 | The exact section equals its source views. The reverse section is proved separately per oracle language. |
| LX-43a | Exact sections E0, E1, E2, E4 and E7–E10. The E3 syntax section is LX-43e for the dialects that row names and stays with LX-3 for the rest. | Unrated | On main: treedelta, fileclass, Go fingerprints and rebuilt delta. Run B1–B3 and B7–B9. Resource classes are before and after pairs. Apply F46 to fingerprints. |
| LX-43b | Reverse load-arc reach and test selection E5 and E6. | Unrated | After LX-40, LX-40d and LX-58, count C2 from stoppers before pinning the pool. The language ships only if C3 clears. Run B4–B6, including native superset and excess median at most 2.0 and p90 at most 5.0 over at least 30 pairs per oracle language. Report config-ref stoppers separately. |
| LX-43e | E3, the syntax section of `review`, for Go, Python and JavaScript (F180). Delivered for Go and JavaScript; Python is not admitted (F213-R3). | Unrated | N43e-B1 zero false yes for Python and JavaScript over at least 200 members each, N43e-B1g Go by construction, N43e-B2 E3 equals its source with zero differences. |
| LX-44 | `fileclass` fact: test, generated, vendored, or none, each with the rule that decided it. Census first of the rules per ring 1 language. | 4 / 2 / 2 | Zero wrong on hand-labelled fixtures per rule. On the pinned corpus, agreement with the native signal where one exists (Go's generated-code marker, the test file conventions each language's test runner uses). A file no rule decides reads none, never a guess. |
| LX-45 | `neighbors NAME\|PATH:LINE`: caller and callee candidates by name, with strategy `same-file`, `imported-file` (the definition is in a file the caller's dependency edges reach) or `tree-name`. Census first. | 4 / 3 / 3 | Precision per strategy and language against resolved edges from the oracle the language program already pins. `same-file` at least 0.95 and `imported-file` at least 0.90, else the strategy is withheld for that language (LU-D5). `tree-name` is published with its precision and is off unless asked for. Recall is published, with no bar. |
| LX-46 | `facts [-root DIR]` composes a policy input document from existing views. The first cut includes a fail-or-unknown Rego helper and three proof recipes for unpinned base images, workflow write grants and registry disclosure. The use-case guide copies the proven fixtures as examples. | 5 / 2 / 2 | The document equals its source views. Tests use the pinned Conftest build and OPA 1.21.2, and prove typed unknown and the `unknown:` denial with a nonzero exit. The syntax-check section joins after LX-3. A pass requires proven capabilities and that section. Seven later recipe bundles carry their own dependencies under T26. |
| LX-47 | `sbom`: CycloneDX JSON from the inventory and the language package pins the dependency readers already read, each component with its pin class and the count of import sites. | 4 / 2 / 2 | Validates against the pinned CycloneDX schema. Every component traces to a fact with its line. A pinned OSV scanner accepts the file in the test. A package the readers cannot pin is listed with no version and its reason. |
| LX-48 | Package graph from lockfiles (which package pulls which), census only: which lockfile formats write edges, what share of pinned corpora they cover, and what a native tool reports. | 4 / 3 / 2 | Census and design, then HOLD for a ruling. |
| LX-49 | Relationship rows and the SQL kit. Rows for call sites, containment, dependency edges (HLP-15), links, resources, inventory and file classes with stable join keys. `rows -ddl sqlite\|duckdb` prints the table definitions and the load statements. Fifteen tested queries: transitive closure, cycles, fan-in and fan-out, who references a name, what imports a package, unused external packages, largest symbols, files with unknowns. | 4 / 2 / 1 | Every query runs in the test on pinned SQLite and DuckDB and its answer equals the matching view where one exists (closure, cycles). Row shapes are additive to rows version 1 or the version changes with a note. |
| LX-50 | Terraform and OpenTofu local module links and same-module references from resource, variable, local, output and module-call nodes. Census first. The graph consumer owns admission under T20. | 4 / 3 / 2 | Pin at least 200 module call sites before proposing bars. Grade local module links and references against the pinned offline OpenTofu evidence. Dynamic blocks, expressions the graph cannot follow and unsupported module sources carry closed unknowns. |
| LX-51 | T34 ceiling on cross-family image topology from written names. [Census reading](../bench/readings/library-excellence/lx-51-cross-family.md). | 4 / 3 / 3 | 11 of 92 builds (12.0%) meet the plain scope, all in one project's fixtures. Two have a different-family consumer. LX-51 is deferred and LX-R37 carries the receipt trigger. |
| LX-54 | `fingerprint` fact: strictly inside each symbol’s own syntax node, a hash of its body tokens and a hash of its signature tokens, after a stated normalization (whitespace and comments dropped, nothing else). No text leaves the reader. Withhold the fingerprint when the exact syntax node is unavailable. Use the fact to compare normalized tokens for a separately identified symbol pair and to find duplicate-body candidates under LU-D9. Go remains partial until development B2, the T35 B7 position reading and the second holdout pass. | 5 / 2 / 1 | Two symbols have equal fingerprints exactly when their normalized token streams are equal: property tests, plus the pinned corpora reformatted by each language's formatter where one is pinned (fingerprints unchanged) and with one token mutated (fingerprints differ). Per ring 1 language. Changing one of two declarations on one line keeps the other fingerprint equal. For Go B7, grade every common key with identical span bytes and a different start offset across the three development pins and their preceding release commits. Require at least 30 comparisons and equality for every pair. |
| LX-54b | Add a second, contextual fingerprint value after the Go holdout (F46). | Unrated | Hash the declaration keyword, const-group position and effective expression, and attached directives. Prove the three LU-D9 unknown cases are decidable from the context. |
| LX-55 | Full refactoring occurrence and path-reference evidence. LX-55a and LX-55b deliver lexical ranges first. Roles, resolved identity and plans await LU-D5 evidence. | 5 / 3 / 3 | Require a pinned resolved oracle at 0.95 precision for every admitted strategy and language, with recall and excluded matches disclosed. Seal the 200-pair move pool before grading move plans. |
| LX-55a | Exact-spelling lexical identifier ranges with separate comment and string match counts. Use the shared T21 range contract. | 5 / 2 / 1 | Go first. Admit Python, JavaScript and TypeScript in that bundle only with whole-selection native range equality. All dialects report 100 percent native range equality or classify each residue. |
| LX-55b | Authored ranges for written local path operands already reported by links or deps. Compose and GitHub Actions first. | 4 / 2 / 2 | Read back every range and compare it with the operand the native loader saw. An endpoint chosen by default or convention carries no range. |
| LX-56 | Python own-ancestor initializer edges marked as package membership. Read uncertain roots incomplete. Keep the mark in exports and evaluate boundaries on written imports (F19 and F23). | 5 / 2 / 2 | Zero Python M3 misses and M4 unclassified on the unchanged LX-40 instrument. Regrade direct edges. Existing pair bytes and the written-import boundary control hold. |
| LX-57 | F58 tsconfig census. The original scope unlocked 0 of 1,577 closures. The rescope decides 0 of 1,829 unknown sites. | 5 / 3 / 3 | CEILING. The byte guard fires in all four roots and removing it admits at most 11.4 percent, below the 20 percent gain floor. The row remains deferred. |
| LX-58 | Admit JSON file results as complete for import and embed through the optional closed `complete_kinds` field. Keep scalar `complete: false` (F24, F31). | 4 / 1 / 1 | Existing bytes hold. A valid JSON result reports exactly `["embed", "import"]`. Two kind-filtered controls pass and the old all-kind COV control still stops. |
| LX-59 | Census written Python roots from literal `package-dir` or `packages` in `pyproject.toml` or `setup.cfg`. | 4 / 2 / 2 | Ceiling under F30. Written roots unlock 0 of 1,198 closures with a missing-config stopper. Directory conventions stay outside admission. |
| LX-60 | Restore DEP-M2 comparability for 102 FastAPI files and re-pin or re-review the COV Python Pyright driver (F27). | 4 / 2 / 2 | Both proofs run clean on main. Require zero incomparable FastAPI files and a matching reviewed Pyright digest. Until it lands, state both gaps on the first line of every Python dependency reading. |
| LX-61 | JavaScript emits `external-unpinned` only with the TypeScript package-absence proof and a distinct code otherwise. | 4 / 2 / 2 | Prove the same-tree workspace control and the full pinned input, and recheck the 21-closure gain before changing the stopper class. |
| LX-62 | F55 Python top-level package absence proof using `outside-tree`. | Unrated | C2 floor is 617 of 3,081. Below it, close at a ceiling. At or above it, build E1–E6. E7 requires 110 of 550 C3 sites. Report the C4 standard-library estimate. Separate holdout after main. |
| LX-63 | Admit every tracked valid UTF-8 path without control characters. Treat names as literal data. | 5 / 2 / 2 | Read the qualifying paths in the seven pins. Round-trip the names in rows, DOT and JSON. Preserve incumbent bytes. |
| LX-65 | Grade Java unique-declaration import bindings against scip-java under F58. | Unrated | Zero disagreements on at least 1,000 graded bound sites, at least 300 on each of two subjects, and a 20 percent gain over all import sites. D3 still decides completeness. Class T uses the tracked template named by the build, counted apart, and stops the build above 1 percent. Separate commons-io and jackson-core holdout. |
| LX-4a | Bounded Go tree reader and find under one acquired root. | 5 / 1 / 1 | Preserve the 13-pin output at both worker settings. The tree content is untrusted and the filesystem is assumed static during a read. |
| LX-4c | Shared supervision with completed items preserved on cancel and SIGINT scoped to supervised verbs. | 4 / 2 / 3 | Exercise both child-boundary controls and the finite caller-owned pipe. Other commands keep their signal behavior. |
| LX-4b | Annotate exact file and line positions with an unresolved state on every other input. | 5 / 2 / 3 | Witness the path under the acquired root and admit one valid line field. Both LX-4a and LX-4c precede this row. |
| LX-5b | `delta` rename and attribution candidates split from LX-5 by F21. Census first and name every strategy. | 4 / 3 / 4 | Preregister per-dialect precision, withhold where it misses and require positive body evidence on both sides of a rename. After LX-43. |
| LX-32b | Kubernetes JSON manifest census (T29). | 3 / 2 / 2 | CEILING. Fourteen candidates in 143 JSON files fell below the 50-candidate floor and 20-file native minimum. Kubernetes resources have YAML-only scope. JSON work is registered under LX-R31. |
| LX-52 | Design record, plan rows, ADR-119, matrix entries for the new views as planned and not runnable. Docs only. | 5 / 1 / 1 | Lands first. Strict plan verification passes. |

The accepted LX-40 design extends `pkg/depgraph` with a generic graph, `Closure`, `StronglyConnected`,
`ShortestPath` and `WriteDOT`. `Dependents` and its callers keep their behavior, covered by the tying test.
A private adapter in `cmd/fathom-lang` feeds the graph. In forward dependency-only closure with import and optional embed,
LX-40b expands proven unconditional Go directories to direct regular members, excluding `_test.go`.
The arcs carry `package-member`. Conditional and refused directories retain `directory-dependency`. Reverse closure applies the checked-in unknown-code table to files
outside its set. An ambiguous code is classed as able to name a tree file. LX-42 and LX-43 inherit this
completeness rule. The stoppers reading lists `external-unpinned` per language. For JavaScript
it counts the reported specifiers matching a package name declared in a tree `package.json`.
The count has no bar. It contributes to the evidence for selecting the next reader row.

F19 adds a dependency-kind filter for `closure`, `cycles` and `paths` over `import`, `embed`, `config-ref`
and `build-input`. F33 makes `import`, `embed` and `build-input` the default load arcs, with `config-ref`
opt-in. Reports name the kinds followed and assess completeness
within that traversal. Complete one cold review of the filter before delivery. LX-42 and LX-43 follow
`config-ref` arcs by default in reverse.

The initial LX-40 reading is MISS and opens with the four Python witnesses. Engine proof permits shipping
partial views with debt naming LX-56. LX-40 remains open until a passing native reread. Repeat the reading
after LX-56 and after Go admission under GOD-4. Go's third bar stays unproven until the evidence passes.

LX-40a introduces a general any-of prerequisite group. The graph views require `read` and use the lowest
state of the applicable `deps` or `links` members. If neither applies, the group is inapplicable. An evidence
entry for a view and dialect holds a reading path, reason and optional cap. Caps only lower the derived
state. A separate view debt entry names its closing row. Fact evidence and fact debt retain their rules.
Python, TypeScript and JavaScript graph cells are partial on the LX-40 reading. Python names the MISS.
After the LX-56 reader proof, the open LX-40 reread owns the Python graph-view debt. Go inherits unmeasured before GOD-4. Link-fed tools are capped unmeasured with a debt
entry pointing to an LX-40 reread over link arcs. Configure and test these rules while the graph views are
planned. LX-40 delivers their named reading and runnable verbs. The F19 rereads own the cap and debt changes.

LX-56 changes `pkg/lang/deps/boundaries/evidence.go` so implied edges cannot affect written-import rules.
The allow-only rule stays clean for the implied edge and still evaluates a written import of the same target.
Change the comparator only if implied edges reach it. Keep the optional marker in the export and exchange
schema with compatibility tests for existing pairs. A written occurrence leaves the pair unmarked. Use one
Changed fragment explaining how to leave marked pairs out. Sequence `result.go` with GOD-2 r5 and use the
rich result for the original LX-40 instrument.

M5 is post-hoc and outside the verdict. Report complete-closure shares per language and subject over import
and embed arcs alone, with M3 and M4 on that population. Add the top five `unsupported-construct` constructs
and `missing-config` inputs per subject, and the three files that stop the most closures for each code. The
architect uses M5 and both tallies to order TypeScript and JavaScript work. F24 originally kept all
edge kinds as the closure default. F33 supersedes it before first release. Import-and-embed-only
completeness was 116/1,314 Python, 34/1,224 TypeScript, 130/1,508 JavaScript and 0/1,391 Go.
The `tsconfig-unprovable` refusal stops 1,577 closures. The first LX-57 census found no gains for its
proposed admissions. LX-R29 precedes LX-R27 in leverage on this reading. `external-unpinned`
is the sole stopper for 21 closures and 1.9 percent of its unknowns name a tree package.

As built (LX-40, verdict MISS). `closure`, `cycles` and `paths` ship over `pkg/depgraph` with a private adapter in
`cmd/fathom-lang` (F17 R1 to R6): the checked-in unknown-code table classes every code as able or unable to name a
tree file, a reverse walk and cycle search apply it to files outside the set and to a stopper inside the set that an outside node reaches within the bound, and a directory edge ends at its
directory node (no expansion, F21-R7; the expansion is LX-40b). F18, LX-61: the JavaScript package resolver proves package absence, so a same-tree workspace package carries
`unresolved-alias` (pinned by `TestGraphStopTableExternalUnpinnedWorkspaceControl`) and `external-unpinned` stays
classed as able to name a tree file until every emitter proves absence. The reading is a MISS and is reported as one (LX-D8).
Python bar 3 fails: a closure-complete file omits what its parent package initializers import. Recommended reader
row: the Python deps reader emits edges from a module to each ancestor `__init__.py` present in the tree. Go bar 3
is unproven because the no-trust setup leaves an empty complete population. The plan box stays open.

LX-42 and LX-43 use LX-54 to report token equality on admitted symbol pairs under LU-D9. Their
structural preservation summary records yes, no or unknown for each of the symbol set (modulo the rename
or move), signatures, dependency edges (modulo renamed nodes), syntax validity and external inputs. These
are source properties. The views make no claim that behavior is preserved. LX-49 adds a duplicate-body query
using the fingerprints.

The syntax section (E3, LX-43e under F180 and F213) is the top-level `syntax` list of `review`, always present
and sorted by path bytes. Each entry carries the path, the dialect, the case (`changed` or `added`) and the new
side's syntax error count, and no position. E3 reads the observation the `check` verb makes for a side,
including its second reading, and has no second implementation of the verdict. The admitted dialects are fixed
in code: Go and JavaScript. A side is decided when its dialect is admitted and its observation reads `proven`,
checked, complete and not `unobserved`; a Go side that counts an error is decided though the reader marks it
incomplete, since a Go count comes only from the Go parser's error list on the same bytes. A side whose second
reading failed or was abandoned is undecided, whatever its count, and the header names it with source `syntax`.
A file is listed when it is changed, both sides are decided and read the same dialect, the old side counts no
error and the new side counts one or more; or when it is added, its new side is decided and counts one or more,
and the old tree, read whole, holds no file with its bytes. A moved, removed or skipped file is never listed.
A side counts only when the bytes its check read hash to the tree delta's identity for that side; a side read
as other bytes (the file changed between the two reads) is withheld and the header names it with source `syntax`
and reason `source-not-delta`. The second reading runs only for a side of a file the first readings would list,
after every other read of the review, so a deadline it reaches stops E3 alone.

The property `new_syntax_error` reads `yes` when E3 lists a file and `unknown` otherwise, never `no`. A `yes`
states, for each listed file, that its new side has a syntax error by the dialect's native tool at the pin and in
the mode LX-3a's run record names (for JavaScript, the module mode that record used); for a changed file, that
the check read no error on the old side; for an added file, that no file with the same bytes existed in the old
tree. The check may miss an error that was already there, since its detection bar is 90 percent.

N43e-B1, zero false `yes`: a member is a file whose new side is decided and accepted by the native tool and whose
old side, if it has one, is decided and counts zero, from two sources counted apart: pairs of the LX-3 corpus
regenerated at its pins (an accepted original as OLD, an accepted mutant as NEW) and the changed and added files
of the LX-43a pool, each new side graded by the native tool. E3 lists no member. The minimum is 200 members per
dialect, and a new side byte-identical to an original LX-3a enrolled does not count. N43e-B1g: the Go check is
the Go parser and so is the native tool, so a false `yes` cannot occur by construction. N43e-B2, E3 equals its
source: an instrument outside the product runs the delivered `check` on each side and applies the rules above,
taking from the review's own output which sides it read, on every pair of the LX-43a pool and every corpus pair
of N43e-B1 and N43e-B3 (Go's corpus pairs included), with zero differences and at least 100 files of admitted
dialects with an error count above zero on a side.

The LX-49 dependency producer slice is `fathom-lang deps -tree`, with a companion that binds the
tree transport and its inventory/skip set (T112-R1). `fathom-lang facts` is the existing overlap,
but it is not reused: it reads through the supervised language route, omits files without a
dialect, has no trust option, emits a different document, and has no companion. A cancellation
after inventory emits a root skip alongside prior skips; the default 30-second deadline is
host-dependent. The companion reader table is limited to the built-in dependency readers under
`-tree`'s trust option. Adding packs, resolvers or declared edges needs a new ruling (T113-R3).
Dependency rows move to version 2 under T110-R6 and T112-R6; the nested `deps` document stays
unchanged. The producer is a deterministic transform with no decision port, so no decision model
applies.

## 6. Register (rated, not selected)

Since ADR-121 (2026-12-23) a trigger's consumer half is void. An entry moves on its evidence half alone, or through a
platform row that supersedes it (`docs/plans/library-platform.md`).

| Id | Idea | V / E / R | State and trigger |
|---|---|---|---|
| LX-R19 | Code owners file reader and an owners join on the impact set | 3 / 2 / 2 | Register. Trigger: LX-43 proven. |
| LX-R20 | Configuration key links: environment reads in code against declarations in Dockerfile, Compose, manifests and workflows | 4 / 3 / 3 | Register. Needs literal call arguments, which references do not carry. Trigger: a consumer asks, then a census per language. |
| LX-R21 | Graph export for graph databases (CSV for node and edge import) | 3 / 1 / 1 | Register. Trigger: a consumer asks. The SQL kit covers the queries. |
| LX-R22 | Affected build targets for Bazel, Gradle and package workspaces | 4 / 4 / 3 | Register. Trigger: LX-41 proven and a consumer with such a build. |
| LX-R23 | SARIF output for `check` and policy results | 3 / 1 / 1 | Register. Trigger: a consumer runs these in code scanning. |
| LX-R24 | Kubernetes and Helm contract facts against API schemas | 4 / 4 / 3 | Register, unchanged from HZ-21. |
| LX-R25 | A ranked repository map built on closure and fan-in | 3 / 2 / 3 | Replaces LX-R1's blocker: fan-in exists after LX-40. Trigger unchanged. |
| LX-R26 | Call-site argument counts, to plan a signature change | 4 / 2 / 3 | Register. Trigger: LX-55 proven. |
| LX-R27 | JavaScript package-absence proof, and imports of a package declared inside the tree resolve to its files or read a distinct unknown code (F18) | 5 / 3 / 3 | The exact absence-only portion is promoted to LX-61. The remaining same-tree resolution work stays registered as LX-R27, with the M5 census trigger met. |
| LX-R28 | Helm value and template links from a render receipt supplied by the caller (T18) | 4 / 4 / 3 | Register. LX-24 ended as a ceiling at 2,112 of 180,328 sites. Trigger: a consumer asks and can run the pinned Helm. Read the supplied receipt. |
| LX-R29 | JSDoc `@import`, `import()` type references and bare-specifier resolution through package manifests | 4 / 3 / 3 | Register. Trigger: the LX-40 reread after LX-57 and LX-58. |
| LX-R30 | Package-name tsconfig `extends` and project `references` (F28) | 3 / 4 / 3 | Offline ceiling. Trigger when a consumer can supply installed packages. Package-name `extends` needs the installed package and resolved config file. Project `references` needs native resolution of the referenced project configs. |
| LX-R31 | Kubernetes resources from JSON manifests (T29). | 3 / 2 / 2 | Trigger when a consumer supplies JSON manifests or a pinned public cohort found for another purpose contains at least 50. Start from the checked JSON design note and the r4 controls. |
| LX-R32 | Precision reading for TypeScript imported-file (F44) | Unrated | Register. Both subjects clear the reach floor. |
| LX-R33 | Follow re-exports as a name-neighbor strategy (F44) | Unrated | Register. The census sizes this at 54 to 63 percent reach. Define the strategy exactly before grading. |
| LX-R34 | Fingerprints for Python, TypeScript and JavaScript (F46) | Unrated | Register. Trigger: the Go holdout and a separate census for each language. |
| LX-R35 | Java dependency resolution by unique declaration (F50) | Unrated | Register. Trigger: a comparison with a build-aware tool on at least 1,000 imports. |
| LX-R36 | Rust inner doc binding (F52) | Unrated | Bind inner docs to the enclosing module in a later reading. Phase 2 leaves them unbound. |
| LX-R37 | Image provenance from consumer-supplied build and deployment receipts that identify the digest and the Dockerfile (T34) | 3 / 3 / 2 | Register. Trigger: a consumer supplies these receipts for at least two projects. |
| LX-R38 | Minimal vendoring for web packages, graded against a bundler's own module graph | Unrated | Register. Trigger: a consumer vendors a JavaScript or CSS package by copy. |
| LX-R39 | Minimal vendoring for Python | Unrated | Register. Trigger: a consumer vendors a Python package by copy. |
| LX-R40 | Let the scalar reverse closure use the cannot class of `outside-tree` (F75) | Unrated | Register. Trigger: the tree-completeness interface is on main and its Python reading with package-context truth has been read. |

T16 reserves LX-53 for the TypeScript and Dockerfile grammar work after LX-3. F24 adds the three fp-ts
parse-error cases, including `src/Either.ts`, each stopping 189 closures. Their grammar cause is undiagnosed.

## 7. Order and lanes

1. LX-52 lands first (integrator, docs only).
2. Substrate: LX-40a, LX-40, LX-54, LX-44, HLP-15. Then LX-41, LX-42 and the LX-55 exact slices. Then LX-43, LX-46, LX-47 and LX-49. Then LX-45, LX-50. LX-5b follows LX-43.
   LX-48 stays at its census under F36. LX-51 stops at the T34 census ceiling.
3. Dependency readers stay the foundation of U1 and U2 and keep their order: Go (GOD rows), Rust (LX-14), the
   Java census (LX-15) and the C family census (LX-16). Tool file-load closures are measured over links in LX-40c.
4. Lanes. `cap`: LX-6 Phase 1 FIX, LX-40a, LX-40, LX-56, LX-54, LX-6 Phase 2, HLP-15, LX-44, LX-42, LX-43 and LX-7.
   Sequence each shared engine change under F15. Cap owns LX-40d as one two-commit bundle after LX-40 and LX-58 are on main. `tools-a`: LX-3 r5 answer, LX-32a YAML cut, HK-1,
   LX-46, LX-47, LX-49, LX-32b JSON, then the delta rebuild after LX-54 reaches main. `tools-b`: LX-4a, LX-55a, LX-4c, LX-55b, LX-4b, LX-25b, LX-50, LX-40c, LX-25c. LX-63 follows LX-4a.
   LX-25c may move earlier if a consumer needs Terraform values sooner and a and b have landed. `god`: the GOD spine stays first when unblocked. During its review waits, take LX-58, the census notes, LX-60 and LX-61 (F33)
   before LX-14, LX-15, LX-16, LX-41 and LX-45. Read the LX-40 instrument from main after it lands. A lane that runs out takes the next unowned row in the order of item 2 and says so in its status.

F52 puts the byte-identity engine fold in its own bundle before LX-6 Phase 2 doc spans. F54 assigns LX-43a to a cloud lane after LX-5a and LX-44 reach main, and cap keeps LX-43b after its graph chain. F55 assigns LX-62 and LX-57 to cloud, count first. LX-57 carries a shared unknown code. F57 assigns cloud LX-41 bundle 1 and keeps the separate LX-41r Go reader fix with god after GOD-4. F58 assigns the Java binding reading LX-65 and gate-time instrument HK-5 to cloud. The separate Rust holdout uses casey/just and zellij-org/zellij, with sharkdp/bat as the substitute.

For the LX-62 holdout, a separate lane pins and reads the first two eligible subjects in order: requests, httpx, click, pytest, pydantic, celery. Each must be absent from the existing calibration pins and have at least 300 `missing-config` records on main. If a reader change follows a holdout, that reading becomes development evidence and the next two names supply the holdout.

T31 assigns tools-a the B2 reformat reading, B7 position reading and Go holdout. T32 started B2 on the Go fingerprints from LAND-75. T35 supersedes the earlier B7 dependency and registers the position pool separately from the move pool. Each reading has its own bundle. The separate Go 1.27.3 B2 reading passes on 17,099 of 17,099 changed spans across 1,391 files. The original 16-symbol reading stays in the record. The Go fingerprint cell stays partial until all three bars pass. LX-54b follows the readings.

T33 pins the Go holdout to the newest release tags of hashicorp/raft and nats-io/nats-server. Commit each subject's
name, URL, ref, tag object, peeled commit and file count before reading either subject. If a subject cannot be
read, the architect names a substitute. Run B2, B3, B5 and B6 once at the development minimums. The separate
reading states the four results, declares the subjects spent and reports aggregate sizes and outcomes by
subject and pooled. A bar below its minimum is inconclusive. For failures, report the count and shape without
paths. Keep the development reading and reader byte-identical.

T35 preserves the [first holdout reading](../bench/readings/library-excellence/lx-54-go-holdout.md) as run. B2 failed at the whole-cohort token guard with one ungraded file and
14,419 of 14,419 comparable symbols equal. B3 passed 1,000 of 1,000, B5 passed 1,139 of 1,139, and B6
was inconclusive at 286 of 300 after its stated deadline. Both subjects are spent. B7 uses each development
pin with the peeled commit of its preceding release. Grade every common key with identical span bytes and a
different start offset, with at least 30 and all values equal. For the second holdout, pin the newest release
of cockroachdb/pebble and etcd-io/raft before the run. Count per-symbol B2 token-guard exclusions and report
inconclusive above 2 percent. B6 draws by seed, skips and counts symbols over 2,000 tokens and grades 300
without a wall-clock deadline. Read B2, B3, B5 and B6 under those rules and the remaining T33 protocol.
The second reading names the first. The Go fingerprint cell stays partial until development B2, B7 and the
second holdout all pass. LX-54b follows the pass.

F26 moves LX-54 ahead of LX-6 Phase 2. The file-level first LX-42 bundle can land while LX-5a waits.
Keep LX-42 open until the full per-file equality and later evidence are proved.

F27 accepts the LX-56 graph bars on the unchanged LX-40 instrument. Python closure-complete falls from 116 to
110 of 1,314, and DEP-M2 complete stays 223 with 102 FastAPI files incomparable. Python view debt waits for the
LX-40 reread. The frozen COV comparison admits and counts only an added package-membership unknown on an
already-incomplete file. Native truth must confirm the three Flask cases. This change on a formerly complete file
or any change to written-edge evidence fails. The COV driver differs from its reviewed digest. LX-56 discloses
both proof gaps and withholds the COV claim until LX-60 repairs the instrument.

F28 stops the original LX-57 scope because the candidate options unlock zero of 1,577 closures. The option
toggles leave written imports to tree files unchanged in the census and add bare package requests. The
proposal keeps `complete` and derives a separate `tree_complete` only when every reached stopper is classed
as unable to name a tree file by the checked-in table.

- Cap counts tree-file closure agreement and the complete share per language and subject with three
  cumulative assumptions. First, classify `external-unpinned` as unable to name a tree file in TypeScript and
  Go. Second, include JavaScript. Third, also remove `tsconfig-unprovable` only where `types` or `importHelpers`
  caused it. Evaluate native M4 equality for each population.
- God compares every written import's binding to a tree file on the pins and fixtures with each option toggled.
  Apply the existing package-absence proof to `tslib` and to each `types` entry as `@types/N` and `N`, accounting
  for `typeRoots`, `paths` and `baseUrl`.

Both lanes used existing readers or captured data. F33 approves the graph projection and LX-61 below.
F33 reserved the LX-57 rescope, F55 opened the gain census, and F58 records its ceiling.

F30 closes LX-59 as a census ceiling. The public Python reading contains 1,314 selected files, of which
1,198 closures reach a `missing-config` stopper. A written package root unlocks none of them. Count a
third tree-completeness case using the existing Python observations and pinned CPython. A top-level
import qualifies for absence only when the tree contains no matching Python file, directory or extension
module anywhere, contains no `.pth` file, and native resolution finds no tree file. Count that precise
class of unknowns and each subject's hypothetical tree-complete share. Separately report the written
forms and hubs behind the 1,120 closures stopped by `dynamic-import`, including literal string calls to
`importlib.import_module` or `__import__`. The count joins the F28 notes. F55 selects the LX-62 absence census and limits standard-library work to the C4 estimate.

F31 adds optional `complete_kinds` to a dependency file result. `complete: true` still attests every kind
and omits the new field. With `complete: false`, the field is sorted and covers only kinds registered
by its dialect or named by its approved row. The schema admits only JSON's exact `["embed", "import"]`
scope. Other readers need their own additive change. Existing results preserve their bytes.

The first LX-40d commit consumes the field. A reached file satisfies the selected-kind completeness
check when its scalar is true or its field contains every followed kind. An explicit all-kind traversal
still needs configuration evidence. First land LX-40 and LX-58. The test covers 28 webpack JSON targets
reached by 38 `require` sites.

F33 adds separate `tree_complete` and its table-classed stoppers after that commit. Both directions keep
scalar `complete`. Over import and embed arcs, observed complete shares and the counterfactual upper bounds
are TypeScript 34 to at most 209 of 1,224, JavaScript 130 to at most 205 of 1,508, Python 116 to 176 of 1,314,
and Go zero before admission and at most 220 to 403 of 1,391 after admission at file granularity. These are
F33's proposal counts (2026-12-02), a projection that assumes the base before LX-56 (no implied initializer
arcs) and before LX-62 (no `outside-tree` emitter), with the 2,317 of 3,081 `missing-config` records whose
tree-file absence pinned CPython confirmed counted as unable to name a tree file; the census then found the
tree-complete populations agreeing with native tree-file closure. F75 records beside them the Python figures
measured on the exact LX-40d stack (LX-56's implied initializer arcs included): 148 of 1,314 tree-complete,
110 of them scalar-complete and 38 tree-only, and 126 of those 148 equal native closure (MISS, F75-R3). An
unknown in a hub can stop every closure reaching it. Cap counts M7 from existing data. Report pooled and
median native-item recall per language and the share of emitted items that are native. Publish M7 in the
reading and docs beside the complete share. Keep Go package-granularity evidence in LX-40b and LX-41.

The seven TS and JS pins include 56 regular paths and 20 directories outside the current path grammar,
along with three symlinks and four Git links. Four pins have at least one of those conditions. Admitting
literal regular paths removes the only inventory stopper in headlessui. Other affected pins still have
link or manifest stoppers. LX-63 covers literal paths. LX-61 closes the JavaScript absence distinction.
God’s separate Python note counts which of 550 from-list ambiguities are decidable by proved package absence
or absence of the named file or directory under the package.

T21 uses one authored range in every later position-bearing view. `start_byte` and `end_byte` are
zero-based byte offsets into the source as written. They identify the range and the end is exclusive.
`line`, `col`, `end_line` and `end_col` are one-based with columns counted in UTF-8 bytes and an
exclusive end. The schema states the unit. Keep existing line fields. Count BOM, CRLF and invalid UTF-8
as authored. Test coordinate agreement with those forms, non-ASCII and astral characters, escapes and
two occurrences on one line.

Land the shared range type in its own commit before LX-55a. LX-54 and the rebuilt delta reuse it.
Go leads LX-55a. Python, JavaScript and TypeScript either pass equality across the whole pinned
selection or follow separately with classified residue. C, C++, C#, Java and Rust await native ranges.
The path census found a line on all 700 Compose and Actions link sites and columns on zero. LX-55b
adds ranges for their eligible written local operands. Typed refactoring inside one language uses the
language server as the reference planner.

T22 keeps tool-file loads in links. The landed native file-endpoint readings cover Compose 74 of 81 sites,
GitHub Actions 170 of 619 and Kustomize 144 of 214. For the first Compose pilot census, only 18 of 102
written sites fit the plain scope, with 12 conservatively native-attested. The three deps cells read
not-applicable. Their graph view evidence stays unmeasured until LX-40c reads `-kinds links`.
LX-49's relationship rows will carry dependency edges and links. A file contributes complete links
only when it has no unknown link site.
Classify each unknown as a stopper using the F17 table. Defaults fixed by the format and independent
of other input count as plain, such as a missing `dockerfile` key under a literal build context. Merge
and inheritance still need separate evidence.

## 8. Risks

- LU-RK1 The library grows into the product. Guard: LU-D1, LX-D5, and every view composes facts in memory with
  nothing persisted.
- LU-RK2 A lower bound is read as the whole. Guard: LU-D3 in every schema, and each recipe shows the incomplete
  case, including the directory node whose files the graph does not read.
- LU-RK3 Candidates are read as resolved. Guard: LU-D5, the word candidate in every field name that carries one,
  and a withheld strategy where the bar is missed.
- LU-RK4 Reinventing tools that exist. Guard: LU-D1, and each row names the tool it feeds.
- LU-RK5 Transitive answers are only as good as the readers under them. Guard: section 7 item 3 keeps the readers
  first, and LX-40's reading states the share of files whose closure is complete per language.

## 9. Decision models

None applies. Reachability, cycles, deltas, classes by rule, and policy inputs are computed from source. The
candidate rows (LX-45, LX-51) are graded against pinned oracles, not judged by a model. Provider `none` is the
whole feature, and not calling a verb is the opt-out.
