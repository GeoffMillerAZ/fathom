# HK-7 reading: reader tests that depend on the 30 second read deadline (2026-12-03)

Lane: issue #409 (gate health). Base: `ea515cd8`. This reading is the inventory the lane's
rule 1 asks for: every test in `pkg/lang`, its subpackages and `cmd/fathom-lang` that reads
through a `lang.Reader` under the production read deadline, what it asserts, and its class.
It also answers the lane's rule 5 question.

## Why

Linux CI on main went red at `12f0ac12a` (run 47042812844) on `TestFixturesHoldTheResultContract`
(`dialects_test.go:172`): "Shape.h was read (dialect "", level "") and is missing one". That
empty answer is what `Reader.Extract` returns when a read passes its deadline and is abandoned:
`Incomplete`, one `read-deadline:` note, no dialect, no level, no skip reason.

What makes a read slow is measured here, not assumed. The first Objective-C read on a fresh
`Reader` compiles the grammar inside that read, and the compile counts against the read's
deadline. On the lane's VM (4 cores, no race detector, nothing else running) the first
`Shape.h` read on a new Reader took 16.1 s, and so did the first read of `Other.h` and `x.m`
on new Readers. A second and third read of `Shape.h` on the same Reader took 2.0 ms and 1.8 ms.
Under the race detector on a loaded runner, that 16 s passes 30 s. A Reader that reads its
first `.h` file pays the compile, and so does every test that builds its own Reader and sweeps
the fixtures.

## Method

Two scratch-tree runs of `go test` over `./pkg/lang/... ./cmd/fathom-lang`, one top-level test
per process (each test binary built once, then run with `-test.run '^Name$'`). Every test
therefore starts with a cold Reader, which is the worst case for that test. Neither change
was committed.

1. **Abandon every production-deadline read.** In this run, `Extract` on a Reader whose
   deadline is `DefaultReadDeadline` returned the exact abandoned answer without reading.
   A test that fails here asserts on what a read says and can be turned red by an abandoned
   read. A test that passes is already safe. The first failing assertion is quoted in the
   table. Running the whole suite in one process undercounts: a panic in
   `TestWithExtractorConcurrentDeterministic` (index out of range on an empty answer) aborts
   the `pkg/lang` binary after 59 tests.
2. **Time every read.** `Extract` logged each read's duration and the Reader's deadline. The
   "Slowest read" column is the longest single read the test made. The runs used no race
   detector and nothing else was running, so the race detector and a loaded runner multiply
   these figures.

A test that makes no read under the production deadline is not listed: it cannot see an
abandoned read. That covers tests whose only reads use a lowered bound and are listed as
deadline tests, and tests that make no reads at all.

## Classes

- **repair here**: a fixture sweep whose slowest read (the cold Objective-C compile, ~17 s)
  is over half the 30 s deadline, and which fails when that read is abandoned. These four get
  the test-only seam (`WithoutReadDeadline` in `pkg/lang/export_test.go`).
- **deadline test, keeps its bound**: about the deadline or the context. Each sets its own
  bound and keeps it (`hangingReader` with a few milliseconds, or a context cancel).
- **already safe**: reads under the production deadline, but passes when every one of those
  reads is abandoned.
- **left: slowest read ≤ 2.3 s**: fails when every read is abandoned, but its slowest cold
  read is 2.2 s at most (7.4 % of the deadline). It is not repaired here: no measured read
  comes near the bound. A later lane can give it the seam if a run shows otherwise. **seam out
  of reach** marks a package outside `pkg/lang`'s own tests. An `export_test.go` hook reaches
  only package `lang` tests, the lane forbids a public option, and `cmd/fathom-lang` reads in
  a child process.

Only `TestFixturesHoldTheResultContract` fails with the CI message ("was read … and is missing
one"). Every other row would fail with its own message, quoted in the table, and each of those
messages is false for an abandoned read in the same way. For example, "Dialects lists ada but
Extract reads none of its samples".

## Inventory

| Class | Package | Test | File | What it asserts (first assertion that fails when every production-deadline read is abandoned) | Reads at 30 s | Reads at a lowered bound | Slowest read (s) | Slowest file | Fails with "was read … missing one" |
|---|---|---|---|---|---:|---:|---:|---|---|
| **repair here** | `pkg/lang` | `TestCallEdgesComeFromCallEngines` | `references_test.go` | references_test.go:158: go reads no call edge, so the list above was checked against nothing for it | 694 | 0 | 16.774 | `Shape.h` | no |
| **repair here** | `pkg/lang` | `TestEveryListedDialectReadsASampleOfItsOwn` | `dialects_test.go` | dialects_test.go:103: Dialects lists ada (level L1) but Extract reads none of its samples: [broken.adb -> / generic_stack.ads -> / shapes.adb -> / sha… | 121 | 0 | 17.124 | `Shape.h` | no |
| **repair here** | `pkg/lang` | `TestFixturesHoldTheResultContract` | `dialects_test.go` | dialects_test.go:172: broken.adb was read (dialect "", level "") and is missing one | 724 | 0 | 17.016 | `Shape.h` | **yes** |
| **repair here** | `pkg/lang` | `TestStructuralKindsHoldNoValue` | `literals_test.go` | literals_test.go:110: TerragruntDependencies is on the list and no fixture of a dialect that is no code produces it | 691 | 0 | 16.656 | `Shape.h` | no |
| deadline test, keeps its bound | `pkg/lang` | `TestAbandonedReadsPastTheCapStartNothingAndRecover` | `deadline_test.go` | passes with every production-deadline read abandoned | 0 | 3 | 0.030 | `a.row` | no |
| deadline test, keeps its bound | `pkg/lang` | `TestCloseDoesNotWaitForAnAbandonedRead` | `deadline_test.go` | passes with every production-deadline read abandoned | 0 | 1 | 0.030 | `a.row` | no |
| deadline test, keeps its bound | `pkg/lang` | `TestCloseDoesNotWaitForAnAbandonedTreeSitterRead` | `deadline_test.go` | passes with every production-deadline read abandoned | 0 | 1 | 0.235 | `a.js` | no |
| deadline test, keeps its bound | `pkg/lang` | `TestExtractContextEndAbandonsTheRead` | `deadline_test.go` | deadline_test.go:79: Extract returned <nil>, want the context's error | 1 | 0 | 0.001 | `a.row` | no |
| deadline test, keeps its bound | `pkg/lang` | `TestExtractReturnsByTheDeadlineAndSaysSo` | `deadline_test.go` | passes with every production-deadline read abandoned | 0 | 2 | 0.101 | `a.row` | no |
| already safe | `cmd/fathom-lang` | `TestAtReadsEachPathOnce` | `at_test.go` | passes with every production-deadline read abandoned | 2 | 0 | 0.001 | `a.go` | no |
| already safe | `cmd/fathom-lang` | `TestExtractWithoutRowsIsNested` | `rows_test.go` | passes with every production-deadline read abandoned | 4 | 0 | 0.002 | `misc.yaml` | no |
| already safe | `cmd/fathom-lang` | `TestLX4ExactViewsWithholdRecoveredSymbols` | `find_test.go` | passes with every production-deadline read abandoned | 1 | 0 | 0.001 | `broken.tf` | no |
| already safe | `cmd/fathom-lang` | `TestLinksWalkLimitsAreDisclosed` | `links_test.go` | passes with every production-deadline read abandoned | 3 | 0 | 0.002 | `a.yaml` | no |
| already safe | `cmd/fathom-lang` | `TestOutlineEqualsViewOutlineOfExtract` | `outline_test.go` | passes with every production-deadline read abandoned | 6 | 0 | 0.002 | `misc.yaml` | no |
| already safe | `cmd/fathom-lang` | `TestRowsEqualViewRowsOfNested` | `rows_test.go` | passes with every production-deadline read abandoned | 8 | 0 | 0.003 | `misc.yaml` | no |
| already safe | `cmd/fathom-lang` | `TestRowsUnreadableFileAndExitCodes` | `rows_test.go` | passes with every production-deadline read abandoned | 1 | 0 | 0.001 | `a.go` | no |
| already safe | `cmd/fathom-lang` | `TestSchemasAcceptGoldens` | `rows_test.go` | passes with every production-deadline read abandoned | 4 | 0 | 0.002 | `misc.yaml` | no |
| already safe | `cmd/fathom-lang` | `TestSupervisedOutputEqualsInProcess` | `supervise_test.go` | passes with every production-deadline read abandoned | 20 | 10 | 0.002 | `misc.yaml` | no |
| already safe | `cmd/fathom-lang` | `TestTreePathRowsRoundTrip` | `tree_path_test.go` | passes with every production-deadline read abandoned | 10 | 0 | 0.497 | `app/#hash/page.ts` | no |
| already safe | `pkg/lang/cue` | `TestOptionIsDeterministic` | `cue_test.go` | passes with every production-deadline read abandoned | 2 | 0 | 0.001 | `app/app.cue` | no |
| already safe | `pkg/lang/cue` | `TestParseNoteCarriesNoSourceText` | `cue_test.go` | passes with every production-deadline read abandoned | 4 | 0 | 0.001 | `p/a.cue` | no |
| already safe | `pkg/lang/langtest` | `TestGoldenIsStableBytes` | `langtest_test.go` | passes with every production-deadline read abandoned | 1 | 0 | 0.001 | `shop.thr` | no |
| already safe | `pkg/lang/view` | `TestRowsJoinRuleGenerated` | `rows_joins_test.go` | passes with every production-deadline read abandoned | 23252 | 0 | 0.004 | `f0.go` | no |
| already safe | `pkg/lang/view` | `TestRowsLosslessGoldens` | `rows_test.go` | passes with every production-deadline read abandoned | 8 | 0 | 0.002 | `cfn.yaml` | no |
| already safe | `pkg/lang` | `TestEnableCompilationCache` | `cache_test.go` | passes with every production-deadline read abandoned | 1 | 0 | 0.205 | `a.py` | no |
| already safe | `pkg/lang` | `TestExtractConcurrentDeterministic` | `reader_test.go` | passes with every production-deadline read abandoned | 126 | 0 | 0.216 | `Dockerfile` | no |
| already safe | `pkg/lang` | `TestGoParseNotesCarryNoIdentifiers` | `literals_test.go` | passes with every production-deadline read abandoned | 4 | 0 | 0.000 | `a.go` | no |
| already safe | `pkg/lang` | `TestHelmTemplateRepeatedAndWideMappingsAreLinear` | `reports_test.go` | passes with every production-deadline read abandoned | 2 | 0 | 0.166 | `chart/templates/d.yaml` | no |
| already safe | `pkg/lang` | `TestLangNeverDialsOrWrites` | `nodial_test.go` | passes with every production-deadline read abandoned | 16 | 0 | 0.233 | `Dockerfile` | no |
| already safe | `pkg/lang` | `TestNotesCarryNoSourceText` | `literals_test.go` | passes with every production-deadline read abandoned | 8 | 0 | 0.005 | `data.json` | no |
| already safe | `pkg/lang` | `TestPackReaderConcurrentAndDeterministic` | `pack_test.go` | passes with every production-deadline read abandoned | 9 | 0 | 0.002 | `idl/shop.thr` | no |
| already safe | `pkg/lang` | `TestRepeatedAndWideYAMLMappingsAreLinear` | `yamllinear_test.go` | passes with every production-deadline read abandoned | 7 | 0 | 0.570 | `data.json` | no |
| already safe | `pkg/lang` | `TestSentinelPositionsAreNotReturned` | `literals_test.go` | passes with every production-deadline read abandoned | 1382 | 0 | 16.641 | `Shape.h` | no |
| already safe | `pkg/lang` | `TestSkipReasonsAreTheClosedSet` | `reader_test.go` | passes with every production-deadline read abandoned | 7 | 0 | 0.352 | `x.h` | no |
| already safe | `pkg/lang` | `TestTruncatedFixturesDoNotPanic` | `panic_test.go` | passes with every production-deadline read abandoned | 5228 | 0 | 17.033 | `Shape.h` | no |
| already safe | `pkg/lang` | `TestYAMLMergeGraphsCostTheSizeOfTheDocument` | `yamlmerge_test.go` | passes with every production-deadline read abandoned | 3 | 0 | 0.030 | `k/pod.yaml` | no |
| left: slowest read ≤ 2.3 s | `pkg/lang` | `ExampleReader_Extract_skipped` | `example_test.go` | fails (no assertion line; see output) | 1 | 0 | 0.000 | `image.bin` | no |
| left: slowest read ≤ 2.3 s | `pkg/lang` | `ExampleReader_Extract` | `example_test.go` | fails (no assertion line; see output) | 1 | 0 | 0.001 | `infra/main.tf` | no |
| left: slowest read ≤ 2.3 s | `pkg/lang` | `ExampleWithExtractor` | `example_test.go` | fails (no assertion line; see output) | 1 | 0 | 0.000 | `a.row` | no |
| left: slowest read ≤ 2.3 s | `pkg/lang` | `FuzzExtract` | `fuzz_test.go` | fuzz_test.go:87: level "" is not a level | 88 | 0 | 0.228 | `app.py` | no |
| left: slowest read ≤ 2.3 s | `pkg/lang` | `TestAPanickingExtractorIsOneFilesFailure` | `panic_internal_test.go` | panic_internal_test.go:42: incomplete=true notes=["read-deadline: the read passed its 30s deadline and was abandoned, so none of its facts are returne… | 2 | 0 | 0.001 | `x.cue` | no |
| left: slowest read ≤ 2.3 s | `pkg/lang` | `TestAzurePipeline211PublicDispatch` | `azurepipeline211_test.go` | azurepipeline211_test.go:18: dispatch= skipped= incomplete=true | 1 | 0 | 0.003 | `azure-pipelines.yml` | no |
| left: slowest read ≤ 2.3 s | `pkg/lang` | `TestBadDialectRefusesTheGoodOnesToo` | `pack_test.go` | pack_test.go:344: good pack: "" | 1 | 0 | 0.003 | `a.widget.json` | no |
| left: slowest read ≤ 2.3 s | `pkg/lang` | `TestBrokenInputIsIncomplete` | `incomplete_test.go` | incomplete_test.go:72: Incomplete is true and Notes gives no reason: [read-deadline: the read passed its 30s deadline and was abandoned, so none of it… | 54 | 0 | 0.215 | `nb/a.ipynb` | no |
| left: slowest read ≤ 2.3 s | `pkg/lang` | `TestCPPContinuedMacroSpan` | `lx11_span_test.go` | lx11_span_test.go:70: missing symbols: map[SUPPLY:[2 6] before:[1 1]] | 2 | 0 | 1.028 | `example.cpp` | no |
| left: slowest read ≤ 2.3 s | `pkg/lang` | `TestCPPMultilineMacroCommentSpan` | `lx11_span_test.go` | lx11_span_test.go:128: missing symbols: map[SUPPLY:[1 4] after:[6 6]] | 2 | 0 | 1.289 | `example.cpp` | no |
| left: slowest read ≤ 2.3 s | `pkg/lang` | `TestCSharpFileScopedNamespaceConditionalSpan` | `lx11_span_test.go` | lx11_span_test.go:101: missing namespace | 8 | 0 | 0.412 | `example.cs` | no |
| left: slowest read ≤ 2.3 s | `pkg/lang` | `TestCSharpFileScopedNamespaceSpan` | `lx11_span_test.go` | lx11_span_test.go:44: missing symbols: map[CSharpClass:[5 8] CSharpMethod:[7 7] CSharpNamespace:[1 11]] | 1 | 0 | 0.436 | `example.cs` | no |
| left: slowest read ≤ 2.3 s | `pkg/lang` | `TestCapabilitiesDefaultCodeFacts` | `capabilities_test.go` | capabilities_test.go:36: default read: dialect="" skipped="" incomplete=true | 9 | 0 | 1.157 | `a.cpp` | no |
| left: slowest read ≤ 2.3 s | `pkg/lang` | `TestCapabilitiesTerraformStructuralSignature` | `capabilities_test.go` | capabilities_test.go:261: the locals declaration did not retain its structural signature | 1 | 0 | 0.001 | `main.tf` | no |
| left: slowest read ≤ 2.3 s | `pkg/lang` | `TestChartAnchorsThatRepeatAKeyAreNotDecoded` | `yamlalias_test.go` | yamlalias_test.go:32: read as complete: incomplete=true notes=[read-deadline: the read passed its 30s deadline and was abandoned, so none of its facts… | 7 | 0 | 0.009 | `chart/Chart.yaml` | no |
| left: slowest read ≤ 2.3 s | `pkg/lang` | `TestChartDependencyThatRepeatsAKeyIsNotDecoded` | `yamlmerge_test.go` | yamlmerge_test.go:129: isolated run of TestChartDependencyThatRepeatsAKeyIsNotDecoded: exit status 1 | 1 | 0 | 0.014 | `chart/Chart.yaml` | no |
| left: slowest read ≤ 2.3 s | `pkg/lang` | `TestChartFieldHoldingAMappingIsCheapToRefuse` | `yamlalias_test.go` | yamlalias_test.go:95: isolated run of TestChartFieldHoldingAMappingIsCheapToRefuse: exit status 1 | 5 | 0 | 0.022 | `chart/Chart.yaml` | no |
| left: slowest read ≤ 2.3 s | `pkg/lang` | `TestCloseWaitsForExtractionsInFlight` | `route_test.go` | panic: test timed out after 9m50s | 1 | 0 | 0.151 | `a.blk` | no |
| left: slowest read ≤ 2.3 s | `pkg/lang` | `TestConanRecipeHeaderMasksItsLiterals` | `literals_test.go` | literals_test.go:397: no ConanRecipe symbol: [] | 1 | 0 | 0.222 | `conanfile.py` | no |
| left: slowest read ≤ 2.3 s | `pkg/lang` | `TestContextIsHonoredBetweenStages` | `limits_test.go` | limits_test.go:107: a 1 ms deadline over a multi-millisecond parse returned <nil>, want DeadlineExceeded | 3 | 0 | 0.465 | `a.py` | no |
| left: slowest read ≤ 2.3 s | `pkg/lang` | `TestDeepNestingIsRefusedNotFatal` | `hardening_test.go` | hardening_test.go:247: the reader did not refuse the nesting: exit status 1 | 114 | 0 | 2.204 | `infra/main.tf` | no |
| left: slowest read ≤ 2.3 s | `pkg/lang` | `TestDockerfileCredentialDefaultsStayOutOfTheResult` | `dockerfile_facts_test.go` | dockerfile_facts_test.go:132: Dockerfile.unknown image.value_class did not disclose an expression | 1 | 0 | 0.187 | `Dockerfile` | no |
| left: slowest read ≤ 2.3 s | `pkg/lang` | `TestDockerfileExternalImagesDoNotJoinToTheirOwnStage` | `dockerfile_facts_test.go` | dockerfile_facts_test.go:140: no "docker.base_image" reference to "alpine" in [] | 1 | 0 | 0.207 | `Dockerfile` | no |
| left: slowest read ≤ 2.3 s | `pkg/lang` | `TestDockerfileImageFacts` | `dockerfile_facts_test.go` | dockerfile_facts_test.go:90: untagged: got map[], want map[image.digest: image.pin_class:untagged image.registry: image.repository:alpine image.tag: i… | 1 | 0 | 0.188 | `Dockerfile` | no |
| left: slowest read ≤ 2.3 s | `pkg/lang` | `TestDockerfileSemanticFacts` | `dockerfile_facts_test.go` | dockerfile_facts_test.go:29: Dockerfile extraction: {Dialect: Language:dockerfile Skipped: Symbols:[] References:[] Unresolved:[] Facts:[] Level: Inco… | 1 | 0 | 0.201 | `Dockerfile` | no |
| left: slowest read ≤ 2.3 s | `pkg/lang` | `TestDockerfileUnknownENVShadowsARG` | `dockerfile_facts_test.go` | dockerfile_facts_test.go:167: unknown ENV shadow of ARG was not disclosed for Dockerfile.seed DERIVED | 1 | 0 | 0.149 | `Dockerfile` | no |
| left: slowest read ≤ 2.3 s | `pkg/lang` | `TestDocumentDialectWithoutADeclaredEdgeReadsAsReference` | `references_test.go` | references_test.go:88: setup: dialect "" with 0 same-file references | 1 | 0 | 0.001 | `site.caddyfile` | no |
| left: slowest read ≤ 2.3 s | `pkg/lang` | `TestExtractDocResult` | `reader_test.go` | reader_test.go:105: dialect "" skipped "" | 1 | 0 | 0.004 | `rules.yml` | no |
| left: slowest read ≤ 2.3 s | `pkg/lang` | `TestExtractGo` | `reader_test.go` | reader_test.go:94: {Dialect: Language:go Skipped: Symbols:[] References:[] Unresolved:[] Facts:[] Level: Incomplete:true Notes:[read-deadline: the rea… | 1 | 0 | 0.001 | `a/a.go` | no |
| left: slowest read ≤ 2.3 s | `pkg/lang` | `TestExtractSkipReasons` | `reader_test.go` | reader_test.go:135: skipped "", want "binary" | 6 | 0 | 0.004 | `misc.yaml` | no |
| left: slowest read ≤ 2.3 s | `pkg/lang` | `TestExtractTerraform` | `reader_test.go` | reader_test.go:66: dialect "" skipped "" level "" | 1 | 0 | 0.001 | `infra/main.tf` | no |
| left: slowest read ≤ 2.3 s | `pkg/lang` | `TestFactValueUnderACredentialKeyIsMasked` | `literals_test.go` | literals_test.go:300: facts: [] | 1 | 0 | 0.000 | `a/b.facts` | no |
| left: slowest read ≤ 2.3 s | `pkg/lang` | `TestFailedInjectedRangeIsIncomplete` | `limits_test.go` | limits_test.go:64: setup: skipped "" dialect "" | 2 | 0 | 1.413 | `page.html` | no |
| left: slowest read ≤ 2.3 s | `pkg/lang` | `TestFlatFilesWithBracketsAreNotRefused` | `hardening_test.go` | hardening_test.go:297: infra/main.tf: skipped "" incomplete=true symbols=0 notes=[read-deadline: the read passed its 30s deadline and was abandoned, s… | 3 | 0 | 0.056 | `infra/main.tf` | no |
| left: slowest read ≤ 2.3 s | `pkg/lang` | `TestGenericReadersAreNamedDialects` | `dialects_test.go` | dialects_test.go:145: x/data.json: dialect "" skipped "" level "", want generic-json | 5 | 0 | 0.005 | `x/data.json` | no |
| left: slowest read ≤ 2.3 s | `pkg/lang` | `TestGoExtractorErrorIsIncomplete` | `incomplete_test.go` | incomplete_test.go:133: a clean read is incomplete: [read-deadline: the read passed its 30s deadline and was abandoned, so none of its facts are retur… | 2 | 0 | 0.000 | `a/b.row` | no |
| left: slowest read ≤ 2.3 s | `pkg/lang` | `TestGoExtractorReferenceGetsAToKey` | `references_test.go` | references_test.go:104: no "uses" reference to "Other" in [] | 2 | 0 | 0.000 | `a/b.row` | no |
| left: slowest read ≤ 2.3 s | `pkg/lang` | `TestGoFingerprintsThroughTheDoor` | `fingerprint_test.go` | fingerprint_test.go:32: F: {Key: Name: Package: Kind: Canonical: Line:0 EndLine:0 Signature: Tier: BodyFingerprint: SignatureFingerprint: Node:<nil> F… | 1 | 0 | 0.001 | `p.go` | no |
| left: slowest read ≤ 2.3 s | `pkg/lang` | `TestGoSymbolScopeIsPinned` | `hardening_test.go` | hardening_test.go:366: Fn reads key\|package "", want "a.Fn\|a" (all: map[]) | 1 | 0 | 0.001 | `a/a.go` | no |
| left: slowest read ≤ 2.3 s | `pkg/lang` | `TestGoTypeCanonicalFollowsTheDeclaration` | `hardening_test.go` | hardening_test.go:350: read 0 of 6 types: [] | 1 | 0 | 0.001 | `a/a.go` | no |
| left: slowest read ≤ 2.3 s | `pkg/lang` | `TestHelmTemplateReportsWhatItDoesNotRead` | `reports_test.go` | reports_test.go:24: dialect "" | 3 | 0 | 0.001 | `chart/templates/deploy.yaml` | no |
| left: slowest read ≤ 2.3 s | `pkg/lang` | `TestHelmTemplateThatIsNoManifestSaysSo` | `yamlmerge_test.go` | yamlmerge_test.go:153: incomplete=true notes=[read-deadline: the read passed its 30s deadline and was abandoned, so none of its facts are returned], w… | 1 | 0 | 0.001 | `chart/templates/list.yaml` | no |
| left: slowest read ≤ 2.3 s | `pkg/lang` | `TestJenkinsfile211PublicDispatch` | `jenkinsfile211_test.go` | jenkinsfile211_test.go:19: Jenkinsfile: dispatch= skipped= incomplete=true | 2 | 0 | 0.612 | `Jenkinsfile` | no |
| left: slowest read ≤ 2.3 s | `pkg/lang` | `TestJoinsBindOneTarget` | `joins_test.go` | joins_test.go:105: Joins is nil | 1 | 0 | 0.001 | `bind.go` | no |
| left: slowest read ≤ 2.3 s | `pkg/lang` | `TestJoinsSameKeySymbols` | `joins_test.go` | joins_test.go:63: Joins is nil | 5 | 0 | 0.480 | `over.ts` | no |
| left: slowest read ≤ 2.3 s | `pkg/lang` | `TestKeyIsPackageDotNameAfterTheUserinfoIsDropped` | `literals_test.go` | literals_test.go:448: {Dialect: Language:unclassified Skipped: Symbols:[] References:[] Unresolved:[] Facts:[] Level: Incomplete:true Notes:[read-dead… | 1 | 0 | 0.001 | `a.uin` | no |
| left: slowest read ≤ 2.3 s | `pkg/lang` | `TestKubernetesEmptyDocumentNotesKeepIncumbentDiagnostic` | `doc_notes_internal_test.go` | doc_notes_internal_test.go:59: malformed document lacks typed disclosure: {Dialect: Language:yaml Skipped: Symbols:[] References:[] Unresolved:[] Fact… | 1 | 0 | 0.001 | `config.yaml` | no |
| left: slowest read ≤ 2.3 s | `pkg/lang` | `TestKubernetesImageUserinfoIsDroppedFromTheKey` | `literals_test.go` | literals_test.go:476: the manifest is not read: {Dialect: Language:yaml Skipped: Symbols:[] References:[] Unresolved:[] Facts:[] Level: Incomplete:tru… | 1 | 0 | 0.004 | `pod.yaml` | no |
| left: slowest read ≤ 2.3 s | `pkg/lang` | `TestKubernetesTemplateKeepsEmbeddedDiagnostic` | `doc_notes_internal_test.go` | doc_notes_internal_test.go:88: embedded diagnostic changed: ["read-deadline: the read passed its 30s deadline and was abandoned, so none of its facts … | 3 | 0 | 0.002 | `config.yaml` | no |
| left: slowest read ≤ 2.3 s | `pkg/lang` | `TestKustomizeFileFormsDiscloseObjectTargets` | `kustomize_file_targets_test.go` | kustomize_file_targets_test.go:81: file and object outcomes = map[], want map[{edge:patch line:4}:{target:overlay/patch.yaml reason:} {edge:patch line… | 1 | 0 | 0.003 | `overlay/kustomization.yaml` | no |
| left: slowest read ≤ 2.3 s | `pkg/lang` | `TestKustomizeInlineStrategicPatchWithholdsBody` | `kustomize_facts_test.go` | kustomize_facts_test.go:66: inline strategic patch failed to read | 1 | 0 | 0.003 | `overlay/kustomization.yaml` | no |
| left: slowest read ≤ 2.3 s | `pkg/lang` | `TestKustomizeInlineStrategicPatchWithholdsCompactYAML` | `kustomize_facts_test.go` | kustomize_facts_test.go:115: strategic patch declaration failed to read | 7 | 0 | 0.001 | `overlay/kustomization.yaml` | no |
| left: slowest read ≤ 2.3 s | `pkg/lang` | `TestKustomizeMalformedStrategicPatchFieldWithholdsBody` | `kustomize_facts_test.go` | kustomize_facts_test.go:153: malformed strategic declaration failed to preserve its document status | 2 | 0 | 0.003 | `kustomization.yaml` | no |
| left: slowest read ≤ 2.3 s | `pkg/lang` | `TestKustomizeSourceDeclarations` | `kustomize_facts_test.go` | kustomize_facts_test.go:20: Kustomize read: {Dialect: Language:kustomize Skipped: Symbols:[] References:[] Unresolved:[] Facts:[] Level: Incomplete:tr… | 1 | 0 | 0.003 | `overlay/kustomization.yaml` | no |
| left: slowest read ≤ 2.3 s | `pkg/lang` | `TestKustomizeStrategicPatchWithholdingPreservesNeighbor` | `kustomize_facts_test.go` | kustomize_facts_test.go:204: neighbor patch has 0 symbols, 0 local references and 0 file references, want one of each | 4 | 0 | 0.002 | `kustomization.yaml` | no |
| left: slowest read ≤ 2.3 s | `pkg/lang` | `TestKustomizeWithheldOrdinalCoalescesPatchReference` | `kustomize_facts_test.go` | kustomize_facts_test.go:231: ordinal collision has 0 local and 0 file references, want one of each | 2 | 0 | 0.001 | `kustomization.yaml` | no |
| left: slowest read ≤ 2.3 s | `pkg/lang` | `TestLX10CallSiteLines` | `lx10_refline_test.go` | lx10_refline_test.go:37: reference count = 0, want 2: [] | 12 | 0 | 1.228 | `p.cpp` | no |
| left: slowest read ≤ 2.3 s | `pkg/lang` | `TestLX10InvocationAndRecoveryLines` | `lx10_refline_test.go` | lx10_refline_test.go:173: reference targets and lines = map[], want map[factory:2 factory():3 nearby:4] | 5 | 0 | 1.020 | `p.cpp` | no |
| left: slowest read ≤ 2.3 s | `pkg/lang` | `TestLX10Ring1ToolReferenceCensus` | `lx10_refline_test.go` | lx10_refline_test.go:95: fixture read: dialect "", incomplete true | 9 | 0 | 0.135 | `Dockerfile` | no |
| left: slowest read ≤ 2.3 s | `pkg/lang` | `TestLX10StandaloneFileLimit` | `lx10_refline_test.go` | lx10_refline_test.go:59: at byte limit: {Dialect: Language:go Skipped: Symbols:[] References:[] Unresolved:[] Facts:[] Level: Incomplete:true Notes:[r… | 1 | 0 | 0.002 | `p.go` | no |
| left: slowest read ≤ 2.3 s | `pkg/lang` | `TestLX22ComposeMatchesPinnedConfig` | `docker_compose_semantic_test.go` | docker_compose_semantic_test.go:65: read: {Dialect: Language:yaml Skipped: Symbols:[] References:[] Unresolved:[] Facts:[] Level: Incomplete:true Note… | 3 | 0 | 0.001 | `stack/compose.yaml` | no |
| left: slowest read ≤ 2.3 s | `pkg/lang` | `TestLX22ComposeTreeUsesDeclaredBuildAndLayerPaths` | `docker_compose_semantic_test.go` | docker_compose_semantic_test.go:263: missing compose.merge / merged-configuration in [] | 6 | 0 | 0.141 | `stack/containers/worker/Dockerfile` | no |
| left: slowest read ≤ 2.3 s | `pkg/lang` | `TestLX22ComposeUsesDirectTypedDeclarations` | `docker_compose_semantic_test.go` | docker_compose_semantic_test.go:333: read: {Dialect: Language:yaml Skipped: Symbols:[] References:[] Unresolved:[] Facts:[] Level: Incomplete:true Not… | 1 | 0 | 0.001 | `stack/compose.yaml` | no |
| left: slowest read ≤ 2.3 s | `pkg/lang` | `TestLX22DockerfileNamesArePathsWithinTheirBuildContext` | `docker_compose_semantic_test.go` | docker_compose_semantic_test.go:417: read: {Dialect: Language:yaml Skipped: Symbols:[] References:[] Unresolved:[] Facts:[] Level: Incomplete:true Not… | 1 | 0 | 0.002 | `stack/compose.yaml` | no |
| left: slowest read ≤ 2.3 s | `pkg/lang` | `TestLX26CompositeStepExpressionsAndUniqueSourcePaths` | `github_actions_semantic_test.go` | github_actions_semantic_test.go:539: read .github/workflows/ci.yml: {Dialect: Language:yaml Skipped: Symbols:[] References:[] Unresolved:[] Facts:[] L… | 36 | 0 | 0.001 | `.github/actions/target/action.yml` | no |
| left: slowest read ≤ 2.3 s | `pkg/lang` | `TestLX26DeclarationAndReferenceRefusals` | `github_actions_semantic_test.go` | github_actions_semantic_test.go:385: .github/actions/composite/action.yml:  <nil> | 11 | 0 | 0.001 | `.github/actions/composite/action.yml` | no |
| left: slowest read ≤ 2.3 s | `pkg/lang` | `TestLX26InvalidActionsRetainWrittenUseSites` | `github_actions_semantic_test.go` | github_actions_semantic_test.go:467: .github/actions/inputs/action.yml: {Dialect: Language:yaml Skipped: Symbols:[] References:[] Unresolved:[] Facts:… | 3 | 0 | 0.001 | `.github/actions/inputs/action.yml` | no |
| left: slowest read ≤ 2.3 s | `pkg/lang` | `TestLX26PinnedActionsFacts` | `github_actions_semantic_test.go` | github_actions_semantic_test.go:83: read: {Dialect: Language:yaml Skipped: Symbols:[] References:[] Unresolved:[] Facts:[] Level: Incomplete:true Note… | 4 | 0 | 0.001 | `.github/workflows/caller.yml` | no |
| left: slowest read ≤ 2.3 s | `pkg/lang` | `TestLaterBadDocumentIsIncomplete` | `hardening_test.go` | hardening_test.go:38: control: want kyverno complete, got dialect "" incomplete=true notes=[read-deadline: the read passed its 30s deadline and was ab… | 10 | 0 | 0.002 | `apps/a.yaml` | no |
| left: slowest read ≤ 2.3 s | `pkg/lang` | `TestMemoryBudgetIsNamedNotATrap` | `limits_test.go` | limits_test.go:29: setup: skipped "" dialect "" | 2 | 0 | 1.028 | `big/defs.py` | no |
| left: slowest read ≤ 2.3 s | `pkg/lang` | `TestNodeReaderAgreesWithDecode` | `yamlmerge_test.go` | yamlmerge_test.go:87: namespace: null reads differently through the node reader: decode=[] node=[] | 3 | 0 | 0.004 | `k/pod.yaml` | no |
| left: slowest read ≤ 2.3 s | `pkg/lang` | `TestNodeReaderFollowsAliasesAndMerges` | `yamlalias_test.go` | yamlalias_test.go:83: the container is lost: incomplete=true notes=[read-deadline: the read passed its 30s deadline and was abandoned, so none of its … | 6 | 0 | 0.004 | `k/pod.yaml` | no |
| left: slowest read ≤ 2.3 s | `pkg/lang` | `TestNodeReaderTakesTheLastOfARepeatedKey` | `yamlmerge_test.go` | yamlmerge_test.go:120: a container's repeated image reads [], want the last | 1 | 0 | 0.004 | `k/pod.yaml` | no |
| left: slowest read ≤ 2.3 s | `pkg/lang` | `TestNotebookCellOverBudgetIsReported` | `reports_test.go` | reports_test.go:108: setup: skipped "" dialect "" | 2 | 0 | 0.951 | `n/big.ipynb` | no |
| left: slowest read ≤ 2.3 s | `pkg/lang` | `TestOutsideModuleBuilds` | `outside_test.go` | outside_test.go:85: outside read: dialect "" skipped "" | 1 | 0 | 0.001 | `main.tf` | no |
| left: slowest read ≤ 2.3 s | `pkg/lang` | `TestPackClaimsAYAMLFileNoBuiltInSettles` | `route_test.go` | route_test.go:49: setup: the built-ins read x/a.rows.yaml as "" skipped "" | 4 | 0 | 0.004 | `x/a.rows.yaml` | no |
| left: slowest read ≤ 2.3 s | `pkg/lang` | `TestPackDialectsAreTriedInIDOrder` | `pack_test.go` | pack_test.go:180: file two pack dialects claim is read by "", want alpha-spec (id order) | 3 | 0 | 0.003 | `x/a.dup.json` | no |
| left: slowest read ≤ 2.3 s | `pkg/lang` | `TestPackDoesNotTakeBuiltInFiles` | `pack_test.go` | pack_test.go:105: package.json read by "", want the built-in package-json | 1 | 0 | 0.001 | `web/package.json` | no |
| left: slowest read ≤ 2.3 s | `pkg/lang` | `TestPackKindTableDoesNotChangeBuiltInCanonicals` | `pack_test.go` | pack_test.go:454: setup: 0 symbols, want 0 | 3 | 0 | 0.001 | `a/a.go` | no |
| left: slowest read ≤ 2.3 s | `pkg/lang` | `TestPackLayerComesAfterContentClaims` | `route_test.go` | route_test.go:34: setup: the built-ins read arm.json as "", so this case proves nothing | 13 | 0 | 0.006 | `user.schema.json` | no |
| left: slowest read ≤ 2.3 s | `pkg/lang` | `TestPackNeverTakesBuiltInOwnedFiles` | `pack_test.go` | pack_test.go:156: setup: the built-ins do not read bin/run (dialect "" skipped "") | 265 | 0 | 0.378 | `bin/run` | no |
| left: slowest read ≤ 2.3 s | `pkg/lang` | `TestPackQueriesRunUnderTheEngineBudget` | `pack_test.go` | pack_test.go:371: a nanosecond deadline did not stop the pack query: 0 symbols, notes [read-deadline: the read passed its 30s deadline and was abandon… | 1 | 0 | 0.000 | `big.thr` | no |
| left: slowest read ≤ 2.3 s | `pkg/lang` | `TestPackReadWithholdsURLUserinfo` | `literals_test.go` | literals_test.go:79: the pack dialect read nothing: {Dialect: Language:json Skipped: Symbols:[] References:[] Unresolved:[] Facts:[] Level: Incomplete… | 1 | 0 | 0.003 | `ui/clock.widget.json` | no |
| left: slowest read ≤ 2.3 s | `pkg/lang` | `TestPackReferenceKeepsItsDeclaredEdge` | `references_test.go` | references_test.go:96: no "uses" reference to "Battery" in [] | 1 | 0 | 0.003 | `ui/clock.widget.json` | no |
| left: slowest read ≤ 2.3 s | `pkg/lang` | `TestPackVariantsKeepTheirOwnQueries` | `pack_test.go` | pack_test.go:407: the variant's extension read [], want the variant's query (ThriftLiteService) | 4 | 0 | 0.001 | `a.thy` | no |
| left: slowest read ≤ 2.3 s | `pkg/lang` | `TestProtoBracketOpenAtEOFIsRefused` | `guards_test.go` | guards_test.go:58: "syntax=\"proto3\";\nservice s{ rpc a(b) returns (c) {": incomplete=true notes=[read-deadline: the read passed its 30s deadline and… | 32 | 0 | 0.000 | `api/x.proto` | no |
| left: slowest read ≤ 2.3 s | `pkg/lang` | `TestQuoteLedDialectsCutEveryLiteralForm` | `literals_test.go` | literals_test.go:642: the source is not read: {Dialect: Language:py Skipped: Symbols:[] References:[] Unresolved:[] Facts:[] Level: Incomplete:true No… | 79 | 0 | 1.630 | `a.cu` | no |
| left: slowest read ≤ 2.3 s | `pkg/lang` | `TestReadFileAlwaysHasADialect` | `hardening_test.go` | hardening_test.go:315: read with dialect "" level "": {Dialect: Language:unclassified Skipped: Symbols:[] References:[] Unresolved:[] Facts:[] Level: … | 260 | 0 | 1.109 | `a.cc` | no |
| left: slowest read ≤ 2.3 s | `pkg/lang` | `TestReferenceToKeyAndEdgeByDialect` | `references_test.go` | references_test.go:31: no "call" reference to "a.G" in [] | 4 | 0 | 0.247 | `app.py` | no |
| left: slowest read ≤ 2.3 s | `pkg/lang` | `TestRegoUnclosedBracketsAreRead` | `panic_test.go` | panic_test.go:25: "package p\na[\n": dialect "" | 9 | 0 | 0.001 | `p.rego` | no |
| left: slowest read ≤ 2.3 s | `pkg/lang` | `TestSecretsAreWithheldByPlace` | `secrets_test.go` | secrets_test.go:96: skipped "", symbols 0: the shape is not read | 28 | 0 | 0.535 | `a.dart` | no |
| left: slowest read ≤ 2.3 s | `pkg/lang` | `TestSecretsAreWithheld` | `secrets_test.go` | secrets_test.go:47: nothing was read, so the test says nothing: {Dialect: Language:terraform Skipped: Symbols:[] References:[] Unresolved:[] Facts:[] … | 13 | 0 | 0.541 | `a.ts` | no |
| left: slowest read ≤ 2.3 s | `pkg/lang` | `TestSiblingsDisclosure` | `reader_test.go` | reader_test.go:158: a YAML file no signal settles, read without siblings, says so: [read-deadline: the read passed its 30s deadline and was abandoned,… | 4 | 0 | 0.003 | `misc.yaml` | no |
| left: slowest read ≤ 2.3 s | `pkg/lang` | `TestSignatureCutsAtTheFirstQuote` | `literals_test.go` | literals_test.go:568: the source is not read: {Dialect: Language:cpp Skipped: Symbols:[] References:[] Unresolved:[] Facts:[] Level: Incomplete:true N… | 24 | 0 | 1.251 | `a.cpp` | no |
| left: slowest read ≤ 2.3 s | `pkg/lang` | `TestSignatureWithholdsNestedAndNonQuoteLiterals` | `literals_test.go` | literals_test.go:335: the source is not read: {Dialect: Language:py Skipped: Symbols:[] References:[] Unresolved:[] Facts:[] Level: Incomplete:true No… | 15 | 0 | 0.995 | `a.scala` | no |
| left: slowest read ≤ 2.3 s | `pkg/lang` | `TestSignatureWithholdsRawVerbatimAndEscapedBacktickLiterals` | `literals_test.go` | literals_test.go:370: the source is not read: {Dialect: Language:cs Skipped: Symbols:[] References:[] Unresolved:[] Facts:[] Level: Incomplete:true No… | 11 | 0 | 1.156 | `a.cpp` | no |
| left: slowest read ≤ 2.3 s | `pkg/lang` | `TestStructuralSignatureEndsBeforeAValue` | `literals_test.go` | literals_test.go:520: no ThriftService symbol: [] | 8 | 0 | 0.305 | `a.nix` | no |
| left: slowest read ≤ 2.3 s | `pkg/lang` | `TestSymbolKeyDocDoesNotPromiseTheLineSeparatesCallers` | `symbol_key_test.go` | symbol_key_test.go:68: main.init references at lines [], want [3 3] | 1 | 0 | 0.001 | `main.go` | no |
| left: slowest read ≤ 2.3 s | `pkg/lang` | `TestSymbolKeyIsNotUniqueForTwoGoInits` | `symbol_key_test.go` | symbol_key_test.go:34: init symbols with Key main.init at lines [], want [3 5] | 1 | 0 | 0.001 | `main.go` | no |
| left: slowest read ≤ 2.3 s | `pkg/lang` | `TestTOMLDeepHeaderIsRefusedAndDeepKeysAreBounded` | `guards_test.go` | guards_test.go:100: deep header: incomplete=true notes=[read-deadline: the read passed its 30s deadline and was abandoned, so none of its facts are re… | 3 | 0 | 0.001 | `crate/Cargo.toml` | no |
| left: slowest read ≤ 2.3 s | `pkg/lang` | `TestTOMLKeyCountIsBounded` | `guards_test.go` | guards_test.go:30: data.toml: skipped "" incomplete=true notes=[read-deadline: the read passed its 30s deadline and was abandoned, so none of its fact… | 4 | 0 | 0.050 | `data.toml` | no |
| left: slowest read ≤ 2.3 s | `pkg/lang` | `TestTimeBudgetIsNamed` | `limits_test.go` | limits_test.go:91: a nanosecond deadline with backstop 30s: incomplete true, notes ["read-deadline: the read passed its 30s deadline and was abandoned… | 2 | 0 | 0.192 | `big/defs.py` | no |
| left: slowest read ≤ 2.3 s | `pkg/lang` | `TestTrailingEmptyDocumentIsComplete` | `incomplete_test.go` | incomplete_test.go:98: tail "---\n": skipped "" incomplete=true notes=[read-deadline: the read passed its 30s deadline and was abandoned, so none of i… | 15 | 0 | 0.003 | `stack.yaml` | no |
| left: slowest read ≤ 2.3 s | `pkg/lang` | `TestURLUserinfoIsWithheldInEveryField` | `literals_test.go` | literals_test.go:44: the extractor's result is not read: {Dialect: Language:unclassified Skipped: Symbols:[] References:[] Unresolved:[] Facts:[] Leve… | 2 | 0 | 0.000 | `a/b.urlx` | no |
| left: slowest read ≤ 2.3 s | `pkg/lang` | `TestUnclassifiedCodeDialectsWithholdTheirSignature` | `literals_test.go` | literals_test.go:591: the source is not read: {Dialect: Language:ruby Skipped: Symbols:[] References:[] Unresolved:[] Facts:[] Level: Incomplete:true … | 3 | 0 | 0.683 | `a.ex` | no |
| left: slowest read ≤ 2.3 s | `pkg/lang` | `TestUnlinkedCUE` | `link_test.go` | link_test.go:22: skipped "", want "not-linked" | 1 | 0 | 0.000 | `a.cue` | no |
| left: slowest read ≤ 2.3 s | `pkg/lang` | `TestUnreadDocumentsAreIncomplete` | `hardening_test.go` | hardening_test.go:77: control reads incomplete: [read-deadline: the read passed its 30s deadline and was abandoned, so none of its facts are returned] | 6 | 0 | 0.001 | `stack.yaml` | no |
| left: slowest read ≤ 2.3 s | `pkg/lang` | `TestUserinfoScrubDoesNotMoveTheHost` | `secrets_test.go` | secrets_test.go:135: https://evil.example?x=@trusted.example/base is not in the Result as written (symbols 0, references 0, incomplete=true): {"dialec… | 5 | 0 | 0.001 | `k/kustomization.yaml` | no |
| left: slowest read ≤ 2.3 s | `pkg/lang` | `TestWellFormedFilesAreComplete` | `incomplete_test.go` | incomplete_test.go:121: list.json reads incomplete: [read-deadline: the read passed its 30s deadline and was abandoned, so none of its facts are retur… | 5 | 0 | 0.003 | `blank.yaml` | no |
| left: slowest read ≤ 2.3 s | `pkg/lang` | `TestWithDialectsReadsPack` | `pack_test.go` | pack_test.go:54: widget: dialect "" skipped "" level "" | 5 | 0 | 0.020 | `idl/shop.thrift` | no |
| left: slowest read ≤ 2.3 s | `pkg/lang` | `TestWithExtractorConcurrentDeterministic` | `extractor_test.go` | panic: runtime error: index out of range [0] with length 0 [recovered, repanicked] | 9 | 0 | 0.000 | `p/x.row` | no |
| left: slowest read ≤ 2.3 s | `pkg/lang` | `TestWithExtractorFailuresStayContained` | `extractor_test.go` | extractor_test.go:149: a panic is not an error: <nil> | 3 | 0 | 0.001 | `x.tf` | no |
| left: slowest read ≤ 2.3 s | `pkg/lang` | `TestWithExtractorReadsAFile` | `extractor_test.go` | extractor_test.go:45: dialect "" skipped "" level "" | 2 | 0 | 0.000 | `a/b.row` | no |
| left: slowest read ≤ 2.3 s | `pkg/lang` | `TestWithExtractorSharesRoutingWithPacks` | `extractor_test.go` | extractor_test.go:73: read by "", want aaa-rows (id order) | 2 | 0 | 0.003 | `ui/clock.widget.json` | no |
| left: slowest read ≤ 2.3 s | `pkg/lang` | `TestYAMLAliasBombIsRefused` | `hardening_test.go` | hardening_test.go:112: the bomb reads: incomplete=true symbols=0 notes=[read-deadline: the read passed its 30s deadline and was abandoned, so none of … | 3 | 0 | 0.020 | `stack.yaml` | no |
| left: slowest read ≤ 2.3 s | `pkg/lang` | `TestYAMLMergeChainOfTwentyIsRead` | `yamlmerge_test.go` | yamlmerge_test.go:58: the container behind a 20-merge chain is lost: incomplete=true notes=[read-deadline: the read passed its 30s deadline and was ab… | 1 | 0 | 0.004 | `k/pod.yaml` | no |
| left: slowest read ≤ 2.3 s; seam out of reach (its fault-hang case keeps a 300ms bound) | `cmd/fathom-lang` | `TestSupervisedFaultCostsOneFileAndTheBatchContinues` | `supervise_test.go` | supervise_test.go:143: a.go did not read as it would have: {Path:a.go Error: Result:0x…} | 6 | 2 | 0.001 | `b.go` | no |
| left: slowest read ≤ 2.3 s; seam out of reach | `cmd/fathom-lang` | `TestAgentCookbook` | `cookbook_test.go` | cookbook_test.go:486: outline text has no header and footer frame: | 41 | 0 | 0.606 | `web/lib.ts` | no |
| left: slowest read ≤ 2.3 s; seam out of reach | `cmd/fathom-lang` | `TestAtExitCodes` | `at_test.go` | at_test.go:160: [{Path:nope.go Start:1 End:1 Status:unknown Enclosing:<nil> Touched:[] Complete:false Error:open … no such file or directory} {Path:ma… | 1 | 0 | 0.001 | `main.tf` | no |
| left: slowest read ≤ 2.3 s; seam out of reach | `cmd/fathom-lang` | `TestAtJSONGolden` | `at_test.go` | at_test.go:46: fathom-lang's JSON changed against testdata/golden/at.json. It is compatibility surface: review the change, then update the golden with… | 12 | 0 | 0.005 | `misc.yaml` | no |
| left: slowest read ≤ 2.3 s; seam out of reach | `cmd/fathom-lang` | `TestAtPrintsNoSourceText` | `at_test.go` | at_test.go:114: expected the enclosing symbol F: | 1 | 0 | 0.001 | `a.go` | no |
| left: slowest read ≤ 2.3 s; seam out of reach | `cmd/fathom-lang` | `TestAtRangeAndLineForms` | `at_test.go` | at_test.go:87: range query: {Path:main.tf Start:1 End:5 Status:unknown Enclosing:<nil> Touched:[] Complete:false Error:} | 2 | 0 | 0.001 | `main.tf` | no |
| left: slowest read ≤ 2.3 s; seam out of reach | `cmd/fathom-lang` | `TestExtractAbsolutePathsAndPerFileErrors` | `main_test.go` | main_test.go:289: an absolute path under -root: {Path:infra/main.tf Error: Result:0x…} | 3 | 0 | 0.001 | `infra/main.tf` | no |
| left: slowest read ≤ 2.3 s; seam out of reach | `cmd/fathom-lang` | `TestExtractPrintsJSON` | `main_test.go` | main_test.go:53: {Files:[{Path:infra/main.tf Result:{Dialect: Level: Symbols:[]}} {Path:a.go Result:{Dialect: Level: Symbols:[]}}]} | 4 | 0 | 0.001 | `infra/main.tf` | no |
| left: slowest read ≤ 2.3 s; seam out of reach | `cmd/fathom-lang` | `TestExtractSiblings` | `main_test.go` | main_test.go:85: alone: dialect "" notes [read-deadline: the read passed its 30s deadline and was abandoned, so none of its facts are returned] | 3 | 0 | 0.002 | `r/tasks/main.yml` | no |
| left: slowest read ≤ 2.3 s; seam out of reach | `cmd/fathom-lang` | `TestFathomLangJSONGolden` | `golden_test.go` | golden_test.go:34: fathom-lang's JSON changed against testdata/golden/extract.json. It is compatibility surface: review the change, then update the go… | 8 | 0 | 0.004 | `misc.yaml` | no |
| left: slowest read ≤ 2.3 s; seam out of reach | `cmd/fathom-lang` | `TestInventoryCommandDisclosesIncompleteTree` | `inventory_test.go` | inventory_test.go:186: unexpected partial inventory {SchemaVersion:1 Inputs:[] FilesRead:2 Skipped:[{Path:.github/workflows/broken.yml Reason:unreadab… | 2 | 0 | 0.126 | `Dockerfile` | no |
| left: slowest read ≤ 2.3 s; seam out of reach | `cmd/fathom-lang` | `TestInventoryCommandKeepsDeclaredConstraints` | `inventory_test.go` | inventory_test.go:98: inventory exit 1: fathom-lang: inventory tree read incomplete; see skipped paths | 4 | 0 | 0.001 | `infra/main.tf` | no |
| left: slowest read ≤ 2.3 s; seam out of reach | `cmd/fathom-lang` | `TestInventoryCommandTracesStandaloneFacts` | `inventory_test.go` | inventory_test.go:24: inventory exit 1: fathom-lang: inventory tree read incomplete; see skipped paths | 14 | 0 | 0.243 | `Dockerfile` | no |
| left: slowest read ≤ 2.3 s; seam out of reach | `cmd/fathom-lang` | `TestInventoryHelmNullDoesNotShiftDependencySites` | `inventory_test.go` | inventory_test.go:309: unexpected partial inventory: {SchemaVersion:1 Inputs:[] FilesRead:1 Skipped:[{Path:Chart.yaml Reason:unreadable Subtree:false}… | 2 | 0 | 0.001 | `Chart.yaml` | no |
| left: slowest read ≤ 2.3 s; seam out of reach | `cmd/fathom-lang` | `TestInventoryKeepsMultilineAndMergedInputFacts` | `inventory_test.go` | inventory_test.go:265: inventory exit 1: fathom-lang: inventory tree read incomplete; see skipped paths | 4 | 0 | 0.001 | `.github/workflows/ci.yml` | no |
| left: slowest read ≤ 2.3 s; seam out of reach | `cmd/fathom-lang` | `TestInventoryProviderWithoutSourceUsesImpliedAddress` | `inventory_test.go` | inventory_test.go:332: inventory exit 1: fathom-lang: inventory tree read incomplete; see skipped paths | 2 | 0 | 0.001 | `main.tf` | no |
| left: slowest read ≤ 2.3 s; seam out of reach | `cmd/fathom-lang` | `TestInventoryRefusesUnwrittenAndLocalInputs` | `inventory_test.go` | inventory_test.go:217: inventory exit 1: fathom-lang: inventory tree read incomplete; see skipped paths | 7 | 0 | 0.001 | `main.tf` | no |
| left: slowest read ≤ 2.3 s; seam out of reach | `cmd/fathom-lang` | `TestKubernetesLinksJSONGolden` | `kubernetes_links_test.go` | kubernetes_links_test.go:9: links exit 1: fathom-lang: links tree read incomplete; see skipped paths | 3 | 0 | 0.003 | `app.yaml` | no |
| left: slowest read ≤ 2.3 s; seam out of reach | `cmd/fathom-lang` | `TestKustomizeLinksJSONGolden` | `kustomize_links_test.go` | kustomize_links_test.go:9: links exit 1: fathom-lang: links tree read incomplete; see skipped paths | 4 | 0 | 0.003 | `base/app.yaml` | no |
| left: slowest read ≤ 2.3 s; seam out of reach | `cmd/fathom-lang` | `TestLX25FactsOnlyResources` | `resources_declarations_test.go` | resources_declarations_test.go:58: links acquired a module relation or failed, exit 1: fathom-lang: links tree read incomplete; see skipped paths | 3 | 0 | 0.001 | `call.tf` | no |
| left: slowest read ≤ 2.3 s; seam out of reach | `cmd/fathom-lang` | `TestLX4FindJSONLinesGoldenAndLimits` | `find_test.go` | find_test.go:30: find exit 1: fathom-lang: find tree read incomplete; see skipped paths | 6 | 0 | 0.002 | `a.go` | no |
| left: slowest read ≤ 2.3 s; seam out of reach | `cmd/fathom-lang` | `TestLinksCLIComposeIncludeSourcePaths` | `links_test.go` | links_test.go:152: links exit 1: fathom-lang: links tree read incomplete; see skipped paths | 3 | 0 | 0.001 | `compose.yaml` | no |
| left: slowest read ≤ 2.3 s; seam out of reach | `cmd/fathom-lang` | `TestLinksDeadlineDisclosesStalledParser` | `links_test.go` | links_test.go:183: links exit 1: fathom-lang: links tree read incomplete; see skipped paths | 1 | 0 | 0.000 | `a.go` | no |
| left: slowest read ≤ 2.3 s; seam out of reach | `cmd/fathom-lang` | `TestLinksJSONGolden` | `links_test.go` | links_test.go:24: links exit 1: fathom-lang: links tree read incomplete; see skipped paths | 4 | 0 | 0.001 | `compose.yaml` | no |
| left: slowest read ≤ 2.3 s; seam out of reach | `cmd/fathom-lang` | `TestOutlineJSONGolden` | `outline_test.go` | outline_test.go:64: fathom-lang's JSON changed against testdata/golden/outline.json. It is compatibility surface: review the change, then update the g… | 8 | 0 | 0.004 | `misc.yaml` | no |
| left: slowest read ≤ 2.3 s; seam out of reach | `cmd/fathom-lang` | `TestOutlineMaxNodesFlag` | `outline_test.go` | outline_test.go:99: -max-nodes 1 output: | 1 | 0 | 0.001 | `a.go` | no |
| left: slowest read ≤ 2.3 s; seam out of reach | `cmd/fathom-lang` | `TestOutlineMultiLineSignatureGolden` | `outline_test.go` | outline_test.go:183: fathom-lang's JSON changed against testdata/golden/outline-multiline.txt. It is compatibility surface: review the change, then up… | 2 | 0 | 0.001 | `multi.go` | no |
| left: slowest read ≤ 2.3 s; seam out of reach | `cmd/fathom-lang` | `TestOutlineNestedGolden` | `outline_test.go` | outline_test.go:167: fathom-lang's JSON changed against testdata/golden/outline-nested.txt. It is compatibility surface: review the change, then updat… | 4 | 0 | 0.214 | `nest.py` | no |
| left: slowest read ≤ 2.3 s; seam out of reach | `cmd/fathom-lang` | `TestOutlineTextGolden` | `outline_test.go` | outline_test.go:48: fathom-lang's JSON changed against testdata/golden/outline.txt. It is compatibility surface: review the change, then update the go… | 12 | 0 | 0.002 | `misc.yaml` | no |
| left: slowest read ≤ 2.3 s; seam out of reach | `cmd/fathom-lang` | `TestPackFlagReadsASamplePackEndToEnd` | `main_test.go` | main_test.go:192: widget: {Dialect: Level: Skipped: Symbols:[] References:[]} | 5 | 0 | 0.069 | `idl/shop.thrift` | no |
| left: slowest read ≤ 2.3 s; seam out of reach | `cmd/fathom-lang` | `TestRowsJSONGolden` | `rows_test.go` | rows_test.go:45: fathom-lang's JSON changed against testdata/golden/rows.jsonl. It is compatibility surface: review the change, then update the golden… | 12 | 0 | 0.004 | `misc.yaml` | no |
| left: slowest read ≤ 2.3 s; seam out of reach | `cmd/fathom-lang` | `TestRowsLoadIntoSQLite` | `rows_test.go` | rows_test.go:544: symbols per canonical kind per file = [], want [] (and at least 3 groups) | 4 | 0 | 0.001 | `x.go` | no |
| left: slowest read ≤ 2.3 s; seam out of reach | `cmd/fathom-lang` | `TestSQLKitDuplicateIdentity` | `sqlkit_test.go` | sqlkit_test.go:465: identity duplicates = [], want a.go\|symbol\|2\|2 | 3 | 0 | 0.001 | `a.go` | no |
| left: slowest read ≤ 2.3 s; seam out of reach | `cmd/fathom-lang` | `TestSQLKitLowerBounds` | `sqlkit_test.go` | sqlkit_test.go:219: Q8 lower_bound = [], want 1 | 4 | 0 | 0.001 | `a.go` | no |
| left: slowest read ≤ 2.3 s; seam out of reach | `cmd/fathom-lang` | `TestSQLKitQueriesLabelled` | `sqlkit_test.go` | sqlkit_test.go:174: Q8 a.helper: | 2 | 0 | 0.001 | `a.go` | no |
| left: slowest read ≤ 2.3 s; seam out of reach | `cmd/fathom-lang` | `TestSupervisedPassesTheSiblingList` | `supervise_test.go` | supervise_test.go:207: the sibling list changes nothing in this fixture, so the test proves nothing | 3 | 0 | 0.002 | `roles/x/tasks/main.yml` | no |
| left: slowest read ≤ 2.3 s; seam out of reach | `cmd/fathom-lang` | `TestSupervisedRestartsAfterEveryFault` | `supervise_test.go` | supervise_test.go:164: {Path:fault-kill.txt Error: Result:0x…} {Path:fault-stack.txt Error: Result:0x…} {Path:a.go Error: Result:0x…} | 1 | 0 | 0.001 | `a.go` | no |
| left: slowest read ≤ 2.3 s; seam out of reach | `pkg/lang/cue` | `TestDeepNestingIsRefusedNotFatal` | `deep_test.go` | deep_test.go:95: the reader did not refuse the nesting: exit status 1 | 70 | 0 | 0.162 | `x.cue` | no |
| left: slowest read ≤ 2.3 s; seam out of reach | `pkg/lang/cue` | `TestFlatCUEIsNotRefused` | `deep_test.go` | deep_test.go:151: skipped "" incomplete=true notes=[read-deadline: the read passed its 30s deadline and was abandoned, so none of its facts are return… | 1 | 0 | 0.305 | `p/x.cue` | no |
| left: slowest read ≤ 2.3 s; seam out of reach | `pkg/lang/cue` | `TestLinkTwiceIsHarmless` | `cue_test.go` | cue_test.go:81: dialect "" | 1 | 0 | 0.001 | `app/app.cue` | no |
| left: slowest read ≤ 2.3 s; seam out of reach | `pkg/lang/cue` | `TestOptionLinksCUEAndTimoni` | `cue_test.go` | cue_test.go:38: cue: dialect "" skipped "" symbols 0 | 2 | 0 | 0.001 | `app/app.cue` | no |
| left: slowest read ≤ 2.3 s; seam out of reach | `pkg/lang/cue` | `TestWithoutOptionCUEIsNotLinked` | `cue_test.go` | cue_test.go:68: app/app.cue: skipped "", want "not-linked" | 2 | 0 | 0.000 | `app/app.cue` | no |
| left: slowest read ≤ 2.3 s; seam out of reach | `pkg/lang/deps` | `ExampleWithPack` | `example_test.go` | fails (no assertion line; see output) | 1 | 0 | 0.007 | `build.task.json` | no |
| left: slowest read ≤ 2.3 s; seam out of reach | `pkg/lang/deps` | `TestDependencyPackResolver` | `extension_test.go` | extension_test.go:189: pack resolver result: {Path:app.task.json Dialect:task-spec Measured:false Trusted:true Complete:false Edges:[] Unknowns:[{From… | 1 | 0 | 0.005 | `app.task.json` | no |
| left: slowest read ≤ 2.3 s; seam out of reach | `pkg/lang/deps` | `TestDependencyPack` | `extension_test.go` | extension_test.go:75: pack unknowns: [{From:app/main.task.json Code:parse-error Raw: Line:0 DecidableBy:[]} {From:app/main.task.json Code:unmeasured-r… | 10 | 0 | 0.006 | `app/main.task.json` | no |
| left: slowest read ≤ 2.3 s; seam out of reach | `pkg/lang/deps` | `TestTreePathPackTargetInLiteralDirectory` | `tree_path_round2_test.go` | tree_path_round2_test.go:108: overlays/env: base.yaml did not resolve: {Path:overlays/env/main.task.json Dialect:task-spec Measured:false Trusted:true… | 6 | 0 | 0.006 | `overlays/env/main.task.json` | no |
| left: slowest read ≤ 2.3 s; seam out of reach | `pkg/lang/langtest` | `TestCheckPackFailures` | `langtest_test.go` | langtest_test.go:86: CheckPack = dialect thrift-lite: shop.thr is read by "" (skipped ""), not by the dialect | 11 | 0 | 0.003 | `clock.widget.json` | no |
| left: slowest read ≤ 2.3 s; seam out of reach | `pkg/lang/langtest` | `TestCheckPackPassesTheSamplePack` | `langtest_test.go` | langtest_test.go:38: dialect thrift-lite: shop.thr is read by "" (skipped ""), not by the dialect | 2 | 0 | 0.004 | `clock.widget.json` | no |
| left: slowest read ≤ 2.3 s; seam out of reach | `pkg/lang/view` | `TestKubernetesCandidateWithoutNamespaceNeedsRender` | `kubernetes_audit_test.go` | kubernetes_audit_test.go:150: config_map_ref rows = [] | 4 | 0 | 0.003 | `deploy/api.yaml` | no |
| left: slowest read ≤ 2.3 s; seam out of reach | `pkg/lang/view` | `TestKubernetesDroppedDocumentNarrowsUnreadable` | `kubernetes_fix353_test.go` | kubernetes_fix353_test.go:66: config_map_ref rows = [] | 6 | 0 | 0.004 | `deploy/api.yaml` | no |
| left: slowest read ≤ 2.3 s; seam out of reach | `pkg/lang/view` | `TestKubernetesNamespaceSelectorMatchesAutomaticNameLabel` | `kubernetes_audit_test.go` | kubernetes_audit_test.go:64: network-policy-ingress-namespace-selector rows = [] | 1 | 0 | 0.004 | `ns-and-policy.yaml` | no |
| left: slowest read ≤ 2.3 s; seam out of reach | `pkg/lang/view` | `TestKubernetesPeerNamespaceSelectorMatchesAutomaticNameLabel` | `kubernetes_audit_test.go` | kubernetes_audit_test.go:93: network-policy-ingress-pod-selector rows = [] | 1 | 0 | 0.005 | `policy-pods.yaml` | no |
| left: slowest read ≤ 2.3 s; seam out of reach | `pkg/lang/view` | `TestKubernetesPeerSelectorKeepsLinkBesideNamespaceNotInTree` | `kubernetes_fix353_test.go` | kubernetes_fix353_test.go:47: network-policy-ingress-pod-selector rows = [] | 2 | 0 | 0.004 | `policy-pods.yaml` | no |
| left: slowest read ≤ 2.3 s; seam out of reach | `pkg/lang/view` | `TestKubernetesReferenceBesideFailedYAMLIsUnreadable` | `kubernetes_fix353_test.go` | kubernetes_fix353_test.go:103: config_map_ref rows = [] | 1 | 0 | 0.004 | `deploy/api.yaml` | no |
| left: slowest read ≤ 2.3 s; seam out of reach | `pkg/lang/view` | `TestKubernetesReferenceUnmatchedBesideIncompleteFileIsUnreadable` | `kubernetes_audit_test.go` | kubernetes_audit_test.go:132: config_map_ref rows = [] | 2 | 0 | 0.002 | `deploy/config.yaml` | no |
| left: slowest read ≤ 2.3 s; seam out of reach | `pkg/lang/view` | `TestKubernetesServiceSelectorWithoutNamespaceNeedsRender` | `kubernetes_fix353_test.go` | kubernetes_fix353_test.go:125: selects rows = [] | 6 | 0 | 0.002 | `svc.yaml` | no |
| left: slowest read ≤ 2.3 s; seam out of reach | `pkg/lang/view` | `TestKubernetesUnkeyedDocumentNarrowsUnreadable` | `kubernetes_fix353_test.go` | kubernetes_fix353_test.go:148: config_map_ref rows = [] | 6 | 0 | 0.002 | `deploy/api.yaml` | no |
| left: slowest read ≤ 2.3 s; seam out of reach | `pkg/lang/view` | `TestLX4TreeDefaultReaderUsesSourceResults` | `tree_test.go` | tree_test.go:103: default tree reader: {Files:[{Path:pkg/a.go Err: Result:{Dialect: Language:go Skipped: Symbols:[] References:[] Unresolved:[] Facts:… | 1 | 0 | 0.002 | `pkg/a.go` | no |

Counts: **repair here**: 4; already safe: 27; deadline test, keeps its bound: 5; left: slowest read ≤ 2.3 s: 116; left: slowest read ≤ 2.3 s; seam out of reach: 57; left: slowest read ≤ 2.3 s; seam out of reach (its fault-hang case keeps a 300ms bound): 1.

## Rule 5: an abandoned read is not distinguishable by its fields alone

An abandoned read has `Dialect == ""`, `Level == ""` and `Skipped == ""`, with `Incomplete`
true and one `read-deadline:` note. The `Result` doc comment says so. A caller that looks at
the fields without `Incomplete` and the notes reads it as "something read this and named
nothing". Callers in the repository that look at those fields:

| Caller | What it looks at | What an abandoned read becomes there |
|---|---|---|
| `cmd/fathom-lang/supervise.go` `abandoned` | `Skipped == SkipBusy`, else a `read-deadline:` note | correctly an abandoned read (reads the note) |
| `cmd/fathom-lang/resources.go` | `Error` prefix `read-deadline:` / `read-busy:` | correctly a read limit (reads the text) |
| `cmd/fathom-lang/find.go` | `Incomplete` or `Skipped` excludes the file; `Dialect` filter | excluded, as unreadable |
| `cmd/fathom-lang/links.go` | `Incomplete`, then `Skipped` | unreadable |
| `pkg/lang/view/links.go` `unreadableLinkFile` | `Err`, `Incomplete`, `Skipped` | unreadable |
| `pkg/lang/view/links_compose.go` | `Incomplete`, `Skipped`, `Dialect` | unreadable |
| `pkg/lang/view/kubernetes_links.go` | `Dialect == ""` with `Skipped` in `"", oversize, busy` and a YAML or JSON extension | a possibly dropped Kubernetes file (same as busy), by its empty fields |
| `pkg/lang/view/tree.go` | `Incomplete` gives reason `unreadable`, else `Skipped` | `unreadable` |
| `pkg/lang/view/view.go` `NewIndex` | `Incomplete` or `Skipped` marks the index incomplete | incomplete index with no symbols |
| `pkg/lang/view/outline.go`, `rows.go` | copy `Dialect`, `Level`, `Skipped`, `Incomplete` to their output | an outline or row with empty dialect and level, `incomplete` true |
| `pkg/lang/view/inventory.go`, `kustomize_links.go`, `kustomize_selectors.go`, `links_github_actions.go` | switch on `Dialect` | not of any dialect, so silently left out |
| `pkg/lang/deps/pack.go` `readPackDependencies` | `Skipped` busy/oversize gives `UnknownReadLimit`; `Incomplete` gives `UnknownParseError`; then `Dialect` | `UnknownParseError`, not `UnknownReadLimit`: a read that ran out of time reads as a parse error |
| `pkg/lang/langtest/langtest.go` `CheckPack` | `Dialect != m.ID` | "is read by \"\" (skipped \"\"), not by the dialect" |
| `pkg/lang/dialects_test.go` (the CI failure) | `Skipped == ""` with empty `Dialect` or `Level` | "was read … and is missing one" (exempted by this lane) |

The question for the maintainer: should an abandoned read be distinguishable by its fields
(a skip reason, or a field of its own) rather than by its note text? The `deps` row above shows
a caller already classifying it as a parse error. This lane proposes nothing in code.

## Repairs

Seam: `WithoutReadDeadline` (and `ReadDeadlineOf`, `Abandoned`) in `pkg/lang/export_test.go`.
The option sets the unexported config's deadline to 0, which `readlimit.Run` reads as no limit,
and a later `WithLimits` sets a bound again. No product file changed. The deadline (30 s,
lower-only), the abandoned-read answer and the public API are as they were.
`TestReadDeadlineValueAndAbandonedShapeArePinned` (`deadline_test.go`) pins the value and
the exact JSON of a read that blocks until released and passes a 5 ms deadline.

| Test | Before | After |
|---|---|---|
| `TestFixturesHoldTheResultContract` | `newReader(t)`; a result with `Skipped == ""` and an empty dialect or level fails as "was read … and is missing one" | `newReader(t, lang.WithoutReadDeadline())`; that sentence exempts an abandoned result (`Incomplete` with a `read-deadline:` note), a new assertion fails if any read is abandoned under the seam, and the slowest read is logged |
| `TestEveryListedDialectReadsASampleOfItsOwn` | `newReader(t)` | `newReader(t, lang.WithoutReadDeadline())`, assertions unchanged |
| `TestStructuralKindsHoldNoValue` | `newReader(t)` | `newReader(t, lang.WithoutReadDeadline())`, assertions unchanged |
| `TestCallEdgesComeFromCallEngines` | `newReader(t)` | `newReader(t, lang.WithoutReadDeadline())`, assertions unchanged |

## Proof

**Bite.** In a scratch tree, each repaired test's `WithoutReadDeadline()` was replaced by
`WithLimits(Limits{ReadDeadline: 1ms})`, and every one failed (no race detector):

```
dialects_test.go:106: Dialects lists ada (level L1) but Extract reads none of its samples: [broken.adb -> / … workers.adb -> /busy workers.ads -> /busy]
dialects_test.go:239: a Reader with no read deadline abandoned 4 reads: [broken.adb generic_stack.ads shapes.adb shapes.ads]
literals_test.go:113: JenkinsParameters is on the list and no fixture of a dialect that is no code produces it
references_test.go:161: go reads no call edge, so the list above was checked against nothing for it
```

`TestFixturesHoldTheResultContract` with its base body (seam and exemption removed) and the
1 ms deadline fails with the original message, as CI did:

```
dialects_test.go:172: broken.adb was read (dialect "", level "") and is missing one
```

(After GOMAXPROCS reads are abandoned the Reader answers `busy` and starts nothing, so only
four reads are abandoned.) The change was removed.

**Load.** Two `-race` test binaries were built, one at this lane's head and one at the base
`ea515cd8`. Each ran `TestFixturesHoldTheResultContract` 20 times, one process per run, with a
busy loop on each of the VM's 4 cores. The two sets ran side by side under the same load.

| | Runs | Failures | Wall time per run (mean / max) | Slowest single read |
|---|---:|---:|---:|---|
| repaired (head) | 20 | **0** | 132 s / 150 s | `Shape.h` 31.6 s; per run 20.5 s to 31.6 s, median 27.6 s |
| unrepaired (base) | 20 | **2** | 131 s / 146 s | not logged by the base test; the 2 failures abandoned `Shape.h` at 30 s |

Both base failures are the CI failure, word for word: `dialects_test.go:172: Shape.h was read
(dialect "", level "") and is missing one`. Under the same load the repaired test's slowest
read passed 30 s (31.6 s) and the test passed. Without the seam that read would have been
abandoned. The load script was interrupted by a session restart after 17 runs of each set, and
runs 18 to 20 of each were completed under the same burner.

**Not repaired: the 174 "left" rows.** Their slowest cold read is at most 2.2 s without the
race detector. The cold Objective-C read is about 17 s without the detector and about 28 s
with it under the burner, so a 2.2 s read would need more than 13 times its unloaded time to
pass the deadline. 58 of them are outside the seam's reach. If one turns red, the same seam
repairs a `pkg/lang` row in one line. A row outside `pkg/lang` needs a seam reachable from its
package, which this lane's rules do not allow.
