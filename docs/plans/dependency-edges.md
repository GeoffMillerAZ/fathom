# Dependency edges

Grammar v2 (`docs/plans/README.md`). Prefixes DEP-, BND-, PF-, COV- and GOD-. Decisions ADR-114, ADR-115 and ADR-117.
[Design](../design/dependency-edges.md) · [Contract](../contracts/dependency-edges.md).

## Records and public door

- [x] (op) Record the accepted dependency-edges boundary, contract, preregistered admission bars and register {id: DEP-0, oracle: lexical, path: ADR.md, pattern: "^## ADR-114: Standalone dependency edges disclose unknowns per file"}
- [x] Public door, closed sets, completeness, deterministic output, CUE schema and API snapshot {id: DEP-1, symbol: ReadFiles, package: pkg/lang/deps, needs: DEP-0}
- [x] Go control reader and independent-oracle grading harness {id: DEP-2, symbol: readGo, package: pkg/lang/deps, reachable_from: ReadFiles, needs: DEP-1}
- [x] JSON CLI with golden and the declared-edge export {id: DEP-3, symbol: declaredPairs, package: cmd/fathom-lang, reachable_from: cmdDeps, needs: "DEP-1,DEP-2"}

## Dialect readings and extension

- [x] TypeScript and JavaScript reader and resolution with DEP-M1 {id: DEP-4, symbol: readTSJSDependencies, package: pkg/lang/deps, reachable_from: ReadFiles, needs: DEP-3}
- [x] Python reader and resolution with DEP-M2 {id: DEP-5, symbol: readPythonDependencies, package: pkg/lang/deps, reachable_from: ReadFiles, needs: DEP-3}
- [x] Dockerfile reader and resolution with DEP-M3 {id: DEP-6, symbol: readDockerfileDependencies, package: pkg/lang/deps, reachable_from: ReadFiles, needs: DEP-3}
- [x] Resolver registration, pack captures where needed, declared edges, trust, conformance helper and runnable example {id: DEP-7, symbol: readPackDependencies, package: pkg/lang/deps, reachable_from: ReadFiles, needs: "DEP-4,DEP-5,DEP-6"}

## Import boundaries (ADJ-5)

Start after DEP-1 through DEP-3 land.

- [x] Evaluate declared direct-edge rules with violated, clean and unverified verdicts; hold the wire model to schema and fixture checks {id: BND-1, symbol: EvaluateBoundaries, package: pkg/lang/deps/boundaries, reachable_from: cmdBoundaries, needs: DEP-3}
- [x] Run the rules from `fathom-lang boundaries --rules` with stable JSON, findings and strict exit status {id: BND-2, symbol: cmdBoundaries, package: cmd/fathom-lang, needs: BND-1}
- [x] (op) Evaluate the rule file in the family gate and match the Go import tests on all seeded forbidden edges {id: BND-3, oracle: lexical, path: Taskfile.yml, pattern: "^    deps: .*record-ids-check, dependency-boundaries", eq: 1, needs: BND-2}
- [-] Read gate evaluations, violations caught before merge and outside uses (BND-M1). Keep if a violation was caught more clearly than by the older tests or an outside use is observed {id: BND-M1, disposition: deferred, reason: "observe use after the boundary gate lands", trigger: "30 days after BND-3 lands", needs: BND-3}

## Engine move and computed path filters (ADJ-6)

- [x] Move the generic closure engine and conformance suite into `pkg/depgraph`. Enforce family import separation and satisfy HOLD-18 {id: DEP-P1a, symbol: Dependents, package: pkg/depgraph, reachable_from: cmdPathFilters, library: true, reason: "The accepted engine door is a standalone library and PF is its separately admitted companion consumer", needs: DEP-7}
- [x] Read push and pull request path filters with platform glob conformance and disclose unevaluated expressions {id: PF-1, symbol: ReadGitHubPathFilters, package: internal/extractor, reachable_from: cmdPathFilters, needs: DEP-P1a}
- [x] Join the declared entry map, direct edges, closure and filters in `fathom-lang pathfilters` and prove the three verdicts and unused patterns {id: PF-2, symbol: checkPathFilterCoverage, package: cmd/fathom-lang, reachable_from: cmdPathFilters, needs: PF-1}
- [x] Wire the first use in a fixture repository and detect every seeded miss with no false misses on the control. The first real consumer is the CI kit after DEP-P1b {id: PF-3, symbol: cmdPathFilters, package: cmd/fathom-lang, reachable_from: TestPathFiltersFixtureFirstUse, needs: PF-2}
- [-] Read the first real workflow wiring and decide whether to keep or demote the check {id: PF-M1, disposition: deferred, reason: "fixture wiring alone does not start the real-use window", trigger: "30 days after the first wiring outside fixtures", needs: "PF-3,DEP-P1b"}

## Coverage of the admitted readers

Use the [coverage preregistration](../design/dependency-edges.md#coverage-of-the-admitted-readers)
for the fixed bars, holdout pins and skips. Land the census before changing a reader.
Bind each implementation row to its new symbol when the change is written.

- [x] (op) Preregister the bars, cohort rules, holdout pins and skipped candidates {id: COV-0, oracle: lexical, path: docs/design/dependency-edges.md, pattern: "^### Holdout pins and selection$", eq: 1}
- [x] Add the test-only blocker census, confirm the development counts and seal the aggregate holdout baselines {id: COV-1, symbol: covMeasure, package: pkg/lang/deps, reachable_from: TestCOVBaseline, needs: COV-0}
- [x] Apply the admitted Python levers with failing and refusal fixtures {id: COV-2, symbol: pythonDeclarations, package: pkg/lang/deps, reachable_from: TestPythonDeclarativeFromList, needs: COV-1}
- [x] Apply the admitted TypeScript and JavaScript levers with failing and refusal fixtures {id: COV-3, symbol: jsdocComments, package: pkg/lang/deps, reachable_from: TestTSJSJSDocTypeImports, needs: COV-1}
- [x] (op) Read Go's first admission against its pinned native oracle (COV-M3) {id: COV-4, oracle: lexical, path: docs/bench/readings/dependency-edges/cov-m3.md, pattern: "^# COV-M3 · Go initial dependency admission", eq: 1}
- [x] (op) Publish the independently confirmed TypeScript and JavaScript final readings and their separate verdicts {id: COV-M1, oracle: lexical, path: docs/bench/readings/dependency-edges/cov-m1.md, pattern: "^# COV-M1 · JavaScript and TypeScript final coverage$", eq: 1, needs: COV-3}
- [x] (op) Publish the independently confirmed Python final reading and verdict {id: COV-M2, oracle: lexical, path: docs/bench/readings/dependency-edges/cov-m2.md, pattern: "^# COV-M2 · Python final coverage$", eq: 1, needs: COV-2}
- [x] (op) Reconcile the admission table, readings, measured ceilings, change notes and public counts {id: COV-5, oracle: lexical, path: docs/bench/readings/dependency-edges/cov-records.md, pattern: "^# COV-5 · Dependency coverage records$", eq: 1, needs: "COV-M1,COV-M2,COV-4"}



## Go dependency admission (LX-13)

Deliver GOD-0 before reader changes. The [preregistration](../bench/readings/dependency-edges/god-0.md) fixes
the pools, native oracle and admission bars. Confirm each row without reading held file results.

- [x] (op) Preregister and dry-run both pools, rehearse aggregate publication and prove stage isolation [GO-D5] [GO-D6] [GO-D7] {id: GOD-0, oracle: lexical, path: docs/bench/readings/dependency-edges/god-0.md, pattern: "^Verdict: READY", eq: 1, needs: COV-4}
- [x] Read Go module directives with native-backed and refusal fixtures [GO-D1] {id: GOD-1, symbol: config, package: pkg/lang/deps, reachable_from: readGo, needs: GOD-0}
- [x] Resolve portable runtime imports and prove the inventory and version-empty encoding [GO-D2] [GO-D9] {id: GOD-2a, symbol: resolveRuntimeImport, package: pkg/lang/deps, reachable_from: readGo, needs: GOD-1}
- [x] (op) Count Go blockers and qualifying exact levers with runtime imports [GO-D4] {id: GOD-3a, oracle: lexical, path: docs/bench/readings/dependency-edges/god-3-runtime.md, pattern: "^# GOD-3a · Go runtime blocker census$", eq: 1, needs: GOD-2a}
- [x] Admit archive pins at the result edge constructor and disclose supplied resolvers [GO-D3] {id: GOD-2b, symbol: AdmitsTarget, package: pkg/lang/deps/internal/goarchive, reachable_from: addEdge, needs: GOD-3a}
- [x] (op) Count remaining Go blockers and qualifying exact levers with archive pins [GO-D4] {id: GOD-3b, oracle: lexical, path: docs/bench/readings/dependency-edges/god-3.md, pattern: "^# GOD-3 · Go dependency blocker census$", eq: 1, needs: GOD-2b}
- [x] (op) Read both pools and reproduce the admission result from a clean clone [GO-D8] {id: GOD-M1, oracle: lexical, path: docs/bench/readings/dependency-edges/god-m1.md, pattern: "^# GOD-M1 · Go dependency admission$", eq: 1, needs: GOD-3b}
- [x] (op) Reconcile Go admission, public contract and GOD-R1 with the reading [GO-D9] {id: GOD-4, oracle: lexical, path: docs/contracts/dependency-edges.md, pattern: "^### Go dependency admission$", eq: 1, needs: GOD-M1}
- [x] (op) Admit the built-in Go reader after the independent held run and bind its default to the measured scope [F107, F102-R4] {id: GOD-F107, oracle: lexical, path: docs/bench/readings/dependency-edges/f107-go-admission.md, pattern: "^# F107 Go dependency admission holdout$", eq: 1, needs: GOD-4}

- [x] (op) Count Go workspace bindings with the F73 test-only model and grade newly complete files in default workspace mode [F72] {id: GOD-5, oracle: lexical, path: docs/bench/readings/dependency-edges/god-5.md, pattern: "^Verdict: CEILING[.]", eq: 1, needs: GOD-4}

- [x] (op) Rerun the Go workspace census once with module-equivalent go and toolchain checks [F76] {id: GOD-5-F76, oracle: lexical, path: docs/bench/readings/dependency-edges/god-5-f76.md, pattern: "^Verdict: CEILING[.]", eq: 1, needs: GOD-5}

- [x] (op) Grade the F76 modeled workspace import sites against default-workspace Go [F78] {id: LX-72-CENSUS, oracle: lexical, path: docs/bench/readings/dependency-edges/lx-72-count.md, pattern: "^Verdict: GO[.]", eq: 1, needs: GOD-5-F76}

- [x] Resolve exact Go workspace imports to package directories and verify the build on development and independent workspace holdouts [F78] {id: LX-72, symbol: resolveWorkspaceImport, package: pkg/lang/deps, reachable_from: readGo, needs: LX-72-CENSUS}

- [ ] Account for Go build constraints in file dependencies and their consumers [F86] {id: LX-73, needs: LX-73a}
- [x] Clear constrained target-file unknowns on existing trusted Go directory imports [F87] [F88] {id: LX-73a, symbol: bindImportTarget, package: pkg/lang/deps, reachable_from: readGo, needs: LX-72}
- [-] LX-73b Close the standalone other-package conditional-sibling slice at the [F111 count ceiling](../bench/readings/library-excellence/lx-73b-lx-73e-go-constraints.md). Go selected 13 of 100 required completions across 8,078 files. [F111] {id: LX-73b, disposition: refused, reason: "The native count reached 13 of the required 100 completions"}
- [-] LX-73e Close marked same-clause sibling edges at the [F112 closure ceiling](../bench/readings/library-excellence/lx-73b-lx-73e-go-constraints.md). The projection changed zero of 8,078 closure completion states. The direct boundary gains inform LX-73g. [F112] {id: LX-73e, disposition: refused, reason: "Following marked siblings changed zero of 8,078 closure completion states"}
- [x] LX-73c Certify Go imports and embeds when every unknown concerns package membership or one of the eight admitted inert directive forms. Keep edges, unknowns and full-file completeness, and grade the exact 74-file mark set and 11 unconditional closures. [F133 reading](../bench/readings/library-excellence/lx-73c-go-directive-completeness.md) {id: LX-73c, symbol: goDependencyInertDirective, package: pkg/lang/deps, reachable_from: ReadFiles, needs: LX-73g}
- [x] Certify Go import and embed evidence when only package membership is unknown [F117] {id: LX-73g, symbol: finishGoKindCompleteness, package: pkg/lang/deps, reachable_from: ReadFiles, needs: LX-73a}
- [x] LX-73h Omit a file's dependency unknowns from the graph stoppers when its `complete_kinds` covers every followed kind. Verify the 541 preregistered Go import-and-embed closure gains on 8,078 starts and default output parity for closure, cycles and paths. [F120 reading](../bench/readings/library-excellence/lx-73h-go-graph-completeness.md) {id: LX-73h, symbol: addDeps, package: pkg/depgraph/compose, reachable_from: "fathom::pkg/depgraph/compose/compose.BuildGraph", needs: LX-73g}

## Deferred

- [-] Audit under-keying by comparing declared inputs, static edges and observed reads (formerly TQ-38) {id: DEP-8, disposition: deferred, reason: "the consumer is named and needs measured static edges", trigger: "DEP-M1 through DEP-M3 have been read and one consumer wires dependency edges"}
- [-] Complete the owner-approved staged migration of the one closure engine {id: DEP-P1, disposition: deferred, reason: "owner-approved 2026-11-18, split into the gated move DEP-P1a and the consumer switch DEP-P1b by ADR-115", trigger: "two of DEP-M1 through DEP-M3 pass B1 and B2", needs: "DEP-P1a,DEP-P1b"}
- [-] Switch the existing CI kit consumer to the family closure engine and reconcile both boundary records {id: DEP-P1b, disposition: deferred, reason: "the consuming repository owns the switch in a separate program", trigger: "DEP-P1a lands and the consumer switch program starts", needs: DEP-P1a}
- [-] Add remaining dialects, cheapest class first {id: DEP-9, disposition: deferred, reason: "first prove the readers and the declared exchange", trigger: "DEP-P1 lands or a second consumer is named"}
