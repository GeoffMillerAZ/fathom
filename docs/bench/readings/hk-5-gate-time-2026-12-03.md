Total: on one 4-vCPU Linux VM the gate takes 2396 s at main's tip (`5561283c` + this lane) and 2405 s at `25ff9e6e0` (+ the same lane commit); those totals pair a partly warm tip with a cold base run, so the like-for-like local comparison is the test step (2189.2 s vs 2089.8 s) and the package sums (+501 test-seconds), not the gate totals; on CI's fast runners 38.3 min vs 35.3 min. The three largest causes of the reported 38 → 62 min growth: (1) the CI runner, not the code: `107911f6b` took 57.7 min and `25ff9e6e0`, three commits and 99 lines later, 35.3 min, two trees whose runs overlapped in time (about 00:00 to 01:00Z and 00:25 to 01:03Z on 2026-12-03), the slower run on the older tree (median package 1.6× slower on the slow draw), about 22 of the 24 minutes; (2) a CPU-bound test step, where every added test-second costs a quarter of a wall second, which is how the code growth of about 500–680 test-seconds becomes about +2–3 min; (3) the largest code cause, the series of tests that measure in a fresh process: `cmd/fathom` +157, `internal/iacfacts` +68 and `internal/analysis/callgraph/cachemem` +40 test-seconds on CI, +265 of the +679, about +62 s of gate wall by the 4.3 ratio (a smaller example: `pkg/lang/view`, +46 s CI and +60 s local, from the treedelta and rows v2 work).

# HK-5 reading: where the gate's time goes (2026-12-03)

Lane: issue #402 (gate health), pull request #406. The instrumentation is `scripts/gate-time.sh`
(lane commit `e4b6d3ad`): `task validate:unleased` now prints per-step wall seconds, the 25
slowest packages of each go test step and every test of 30 s or more at its end.

## Method

- **Machine.** One cloud VM: Linux, 4 vCPUs (Intel Xeon @ 2.10 GHz), 15 GiB. The session's
  own index daemon ran in the background (2–9 % of one CPU); nothing else ran during a reading.
- **Tip.** Branch head `c1ca4674` = main `5561283c` merged with the lane commit. One run: the
  pre-push gate of the lane's push (`fathom gate: validate PASS`, clean=1).
- **Warmth: the tip run was partly warm, base run 1 was cold.** The build cache held most of the
  tip's compiles: store-purego took 1.7 s, build 20.7 s and vet 114.3 s at the tip, against
  129.6 s, 234.6 s and 246.2 s in base run 1. So the gate totals (2396 s vs 2405 s) are not
  like for like; the test step (2189.2 s vs 2089.8 s) and the package sums are. Whether any
  test-step package reported `(cached)` at the tip was not recorded: the summary removes its
  records by design, the lane's first session ended with its container, and only the summary's
  tables survive. Those tables (the 25 slowest packages and every test of 30 s or more) show no
  cached package; a smaller package cached at the tip cannot be ruled out, and any such package
  drops its base time out of the +501 sum, which would make +501 a lower bound.
- **Base.** A scratch worktree outside the repository at `25ff9e6e0` with the lane commit
  cherry-picked (never pushed). Two runs. Both are red on seven `cmd/fathom` console tests
  (`TestConsoleNow_*`, `TestConsolePagesRenderTheirVerbs`, `TestConsoleWaveF_*`,
  `TestConsoleFleet_TableSortFilterAndRollup`, `TestConsoleProgressPage`) because the worktree
  sat under `/tmp`, which fathom treats as a scratch clone (the premise `ci.yml` works around by
  moving TMPDIR). The tests ran to completion, so their time is in the reading; the failures say
  nothing about `25ff9e6e0`.
- **The second run is not a noise repeat everywhere.** `go test` caches passing results, so base
  run 2 reported 85 of 211 packages `(cached)` (shown `–` below). It is a warm re-run. Packages
  that ran in both runs give the noise bound.
- **Ceiling.** The tip ran once locally: the lane's time budget (about 3 hours) ran out after the
  third full gate. The CI runs below stand in for the tip's repeat.
- **CI, the reference machine.** This pull request's push run 47045904222 (tree `ea78db7f`, the
  same tree as the local tip run; 38.3 min, a fast runner) and its pull_request run 47045945956
  (the merge with main `ea515cd8`; 63.1 min, a slow runner, red on
  `TestFixturesHoldTheResultContract`, the same failure main's own run 47042812844 had at
  `12f0ac12a` before this lane). Main's own run at `25ff9e6e0` (run id 47003138627, job id
  143900944548; 35.3 min, no instrumentation) gives CI package times from its `ok` lines.

## The runner, not the code

The `task validate` step on main's push runs from 2026-12-02 12:09Z to 2026-12-03 05:28Z (28 runs) falls
in three clusters, in no commit order: 34.8–37.8 min (8 runs), 44.0–45.4 min (5) and
56.9–60.2 min (15). `107911f6b`, three commits before `25ff9e6e0` (99 lines: one deps result
code and its tests), took 57.7 min; `25ff9e6e0` took 35.3 min. These are two trees, not one,
and their runs overlapped in time (about 00:00 to 01:00Z and 00:25 to 01:03Z on 2026-12-03):
the slower run is the older tree. Both runs used the same image
(ubuntu-26.04, 20261122.9.1) and restored the same 2.09 GB Go cache. Every package of 20 s or
more was slower in the slow run: ratio 1.35 to 2.02, median 1.58 (`25ff9e6e0` against
`0ce178089`: 1.40 to 3.91, median 1.64; the 3.91 is `pkg/lang/view`, below). No CI log names the
runner's CPU, so the lane's second commit (`a08bac56`) adds a `gate-time: host:` line naming the
CPU count and model.

## The tables

The tip's local run, both base runs, and the two CI runs of this pull request. `–`: not run in
that step, or cached.

#### Steps (wall seconds; steps run concurrently)

| step | tip local | base local 1 | base local 2 (warm) | tip CI push (fast runner) | tip+main CI PR (slow runner) |
|---|---:|---:|---:|---:|---:|
| test | 2189.2 | 2089.8 | 2015.1 | 1927.9 | 3105.6 |
| perfgate | 207.0 | 314.9 | 149.8 | 360.9 | 501.9 |
| dependency-boundaries | 196.7 | 301.6 | 128.0 | 367.2 | 509.5 |
| scripts-check | 186.3 | 288.4 | 134.1 | 346.9 | 465.3 |
| stranger-check | 160.7 | 270.8 | 100.4 | 345.0 | 471.1 |
| clean-clone-check | 150.1 | 256.6 | 97.2 | 306.8 | 418.2 |
| simulink-gate | 145.4 | 253.2 | 76.8 | 225.9 | 347.4 |
| bench-l0-gate | 121.8 | 215.7 | 2.5 | 334.9 | 465.1 |
| vet | 114.3 | 246.2 | 11.9 | 252.3 | 329.7 |
| cue-vet | 33.8 | 81.5 | 21.9 | 57.8 | 78.0 |
| build | 20.7 | 234.6 | 4.4 | 56.3 | 66.0 |
| fmt-check | 14.9 | 29.3 | 10.5 | 17.3 | 26.6 |
| tenancy-lint | 13.8 | 29.7 | 9.5 | 25.6 | 36.6 |
| config-audit | 4.4 | 4.2 | 2.2 | 7.2 | 11.9 |
| merge-debris-check | 2.2 | 1.8 | 2.0 | 2.9 | 6.0 |
| store-purego | 1.7 | 129.6 | 2.1 | 145.9 | 203.7 |
| intent-guard-check | 1.5 | 2.3 | 1.2 | 3.2 | 3.8 |
| lx-parity | 1.5 | 5.6 | 1.4 | 6.1 | 7.1 |
| record-ids-check | 1.0 | 1.2 | 0.7 | 2.7 | 2.4 |
| changelog-check | 0.6 | 2.1 | 1.3 | 2.7 | 3.2 |
| intent-index-check | 0.6 | 0.6 | 0.5 | 1.0 | 1.6 |
| testkit-schema-check | 0.4 | 0.4 | 0.5 | 0.1 | 0.8 |
| vendor-check | 0.4 | 0.3 | 0.5 | 0.4 | 0.9 |
| **gate wall** | **2396.4** | **2404.8** | **2165.0** | **2295.2** | **3615.1** |

#### Slowest test packages, step `test` (top 25 at the first column; seconds)

| package | tip local | base local 1 | base local 2 (warm) | tip CI push (fast runner) | tip+main CI PR (slow runner) |
|---|---:|---:|---:|---:|---:|
| `internal/fusion` | 767.3 | 716.6 | 780.5 | 763.2 | 1327.2 |
| `internal/extractor` | 749.3 | 675.5 | 777.9 | 729.0 | 1287.3 |
| `pkg/lang` | 694.0 | 712.6 | 746.3 | 540.0 | 863.6 |
| `cmd/indexbench` | 675.0 | 552.7 | 594.7 | 591.3 | 1006.3 |
| `cmd/fathom [shard 2]` | 659.9 | 582.8 | 594.8 | 553.3 | 847.6 |
| `cmd/fathom [shard 3]` | 606.2 | 550.8 | 563.0 | 518.8 | 798.5 |
| `cmd/fathom [shard 1]` | 545.1 | 541.7 | 518.4 | 464.8 | 738.5 |
| `schema/benchenv` | 544.0 | 567.5 | – | 350.0 | 587.2 |
| `internal/extractor/tsengine` | 531.6 | 479.1 | 562.0 | 493.3 | 844.7 |
| `internal/hclbound` | 494.5 | 517.1 | 546.5 | 523.7 | 851.0 |
| `cmd/fathom [shard 4]` | 479.8 | 433.2 | 448.3 | 407.1 | 639.5 |
| `internal/iacfacts` | 299.6 | 293.0 | 309.8 | 327.6 | 553.1 |
| `cmd/fathom-lang` | 278.7 | 236.9 | 267.5 | 257.1 | 352.0 |
| `internal/fusion/perfgate` | 199.5 | 215.8 | 143.3 | 280.7 | 399.4 |
| `internal/store` | 182.3 | 191.9 | 199.2 | 161.8 | 278.2 |
| `internal/analysis/callgraph/cachemem` | 178.8 | 170.9 | – | 178.6 | 257.6 |
| `pkg/lang/cue` | 151.5 | 159.1 | – | 131.8 | 207.8 |
| `internal/mcp` | 122.3 | 116.2 | 101.8 | 107.4 | 150.3 |
| `internal/scenariobench/guardsm1` | 119.8 | 122.8 | 115.2 | 94.0 | 153.0 |
| `pkg/lang/view` | 103.1 | 42.7 | – | 80.6 | 133.8 |
| `internal/intent` | 90.0 | 98.5 | 97.4 | 79.7 | 133.4 |
| `internal/scenariobench` | 69.0 | 69.6 | 57.0 | 60.2 | 92.0 |
| `internal/scenariobenchwired` | 64.5 | 65.8 | 1.4 | 55.2 | 88.6 |
| `internal/semantic` | 44.7 | 48.8 | 50.7 | 35.1 | 58.5 |
| `internal/benchprep` | 43.1 | 40.1 | 40.0 | 37.5 | 51.4 |
| sum of every package line | 9428 | 8927 | 8103 | 8467 | 13632 |

#### Difference by package, tip minus base (seconds; the 15 largest by size at each pairing)

local: tip vs base run 1:

| package | base | tip | tip − base |
|---|---:|---:|---:|
| `cmd/indexbench` | 552.7 | 675.0 | +122.3 |
| `cmd/fathom [shard 2]` | 582.8 | 659.9 | +77.1 |
| `internal/extractor` | 675.5 | 749.3 | +73.9 |
| `pkg/lang/view` | 42.7 | 103.1 | +60.4 |
| `cmd/fathom [shard 3]` | 550.8 | 606.2 | +55.4 |
| `internal/extractor/tsengine` | 479.1 | 531.6 | +52.5 |
| `internal/fusion` | 716.6 | 767.3 | +50.6 |
| `cmd/fathom [shard 4]` | 433.2 | 479.8 | +46.7 |
| `cmd/fathom-lang` | 236.9 | 278.7 | +41.8 |
| `schema/benchenv` | 567.5 | 544.0 | -23.5 |
| `internal/hclbound` | 517.1 | 494.5 | -22.6 |
| `pkg/lang` | 712.6 | 694.0 | -18.6 |
| `internal/fusion/perfgate` | 215.8 | 199.5 | -16.3 |
| `internal/lint/tenancy` | 26.7 | 12.9 | -13.8 |
| `internal/store` | 191.9 | 182.3 | -9.6 |
| sum of every package line | 8927 | 9428 | +500 |

CI, both on a fast runner: tip push run vs main's own run at `25ff9e6e0` (uninstrumented, from its ok lines):

| package | base | tip | tip − base |
|---|---:|---:|---:|
| `internal/hclbound` | 433.3 | 523.7 | +90.4 |
| `internal/extractor` | 658.3 | 729.0 | +70.8 |
| `internal/iacfacts` | 260.1 | 327.6 | +67.5 |
| `internal/fusion` | 695.8 | 763.2 | +67.4 |
| `cmd/fathom [shard 3]` | 470.9 | 518.8 | +47.9 |
| `pkg/lang/view` | 34.5 | 80.6 | +46.1 |
| `cmd/fathom [shard 2]` | 509.1 | 553.3 | +44.2 |
| `internal/analysis/callgraph/cachemem` | 139.1 | 178.6 | +39.5 |
| `cmd/fathom [shard 4]` | 369.8 | 407.1 | +37.3 |
| `cmd/indexbench` | 554.9 | 591.3 | +36.4 |
| `internal/extractor/tsengine` | 459.2 | 493.3 | +34.1 |
| `internal/fusion/perfgate` | 249.3 | 280.7 | +31.3 |
| `cmd/fathom [shard 1]` | 437.5 | 464.8 | +27.3 |
| `schema/benchenv` | 371.2 | 350.0 | -21.3 |
| `cmd/fathom-lang` | 238.6 | 257.1 | +18.4 |
| sum of every package line | 7788 | 8467 | +679 |

Run-to-run noise on this VM, base run 1 vs run 2 at the same commit, packages of 100 s or more that ran in both (not cached): `internal/extractor` +102, `internal/extractor/tsengine` +83, `internal/fusion/perfgate` -72, `internal/fusion` +64, `cmd/indexbench` +42, `pkg/lang` +34, `cmd/fathom-lang` +31, `internal/hclbound` +29, `cmd/fathom [shard 1]` -23, `internal/iacfacts` +17.

#### Tests of 30 s or more, tip local (top-level tests; subtests omitted here, the log lists them)

| seconds | step | package | test |
|---:|---|---|---|
| 457.2 | test | `internal/extractor/tsengine` | `TestPolyglotIngestHoldsModulePool` |
| 346.7 | test | `internal/hclbound` | `TestFamilyNeverOverflowsOrCrawls` |
| 247.0 | test | `pkg/lang` | `TestDeepNestingIsRefusedNotFatal` |
| 199.1 | perfgate | `internal/fusion/perfgate` | `TestTypedEdges_PerformanceGate` |
| 185.4 | test | `schema/benchenv` | `TestValidateEnvironmentRecords_NegativeShape` |
| 153.5 | test | `cmd/indexbench` | `TestRetimeCompileDB` |
| 147.0 | test | `pkg/lang/cue` | `TestDeepNestingIsRefusedNotFatal` |
| 120.8 | test | `internal/store` | `TestPutObservationsLargeCallLists` |
| 118.7 | test | `internal/scenariobench/guardsm1` | `TestGuardsM1ViolationProbesFireAndClear` |
| 107.5 | dependency-boundaries | `cmd/fathom-lang` | `TestFamilyDependencyBoundaryGate` |
| 107.1 | test | `pkg/lang` | `TestEveryListedDialectReadsASampleOfItsOwn` |
| 97.5 | test | `internal/analysis/callgraph/cachemem` | `TestCachedCallGraph_SequentialChurnDoesNotLeak` |
| 85.4 | test | `internal/extractor` | `TestSniffPrefilterNeverChangesAnAnswer` |
| 81.2 | simulink-gate | `internal/extractor` | `TestReadSimulinkModelHeapBound` |
| 80.3 | test | `internal/analysis/callgraph/cachemem` | `TestCachedCallGraph_ConcurrentMissesDoNotLeak` |
| 78.2 | test | `schema/benchenv` | `TestEnvironmentRequest_Negatives` |
| 63.5 | test | `internal/scenariobenchwired` | `TestRenderArm_WiredKeepsRealFathomInitHooks` |
| 60.4 | test | `cmd/fathom` | `TestRuleContextCapacityEvictsOldest` |
| 54.4 | test | `cmd/fathom-lang` | `TestAgentCookbook` |
| 53.2 | test | `internal/hclbound` | `TestDroppedForDirectiveDoesNotHideLiterals` |
| 52.2 | test | `schema/benchenv` | `TestValidateConceptInventory_Expectations` |
| 48.4 | test | `pkg/lang/view` | `TestRowsJoinRuleGenerated` |
| 47.7 | test | `cmd/indexbench` | `TestLangLoopTask` |
| 46.0 | test | `schema/benchenv` | `TestValidateEnvironmentRecords_NoAuthoredPass` |
| 45.7 | test | `internal/extractor` | `TestDialectGoldens` |
| 44.6 | test | `cmd/fathom` | `TestPlatformIngestFauxtown` |
| 43.5 | test | `internal/extractor` | `TestReferencesQueriesCompile` |
| 43.2 | test | `pkg/lang` | `TestTruncatedFixturesDoNotPanic` |
| 41.8 | test | `pkg/lang` | `TestFixturesHoldTheResultContract` |
| 41.1 | test | `cmd/indexbench` | `TestCmdLangOracleCUDACompanionTiers` |
| 39.3 | test | `pkg/lang/view` | `TestPropertyPinnedGoldenResultsMatchReference` |
| 39.3 | test | `pkg/lang` | `TestStructuralKindsHoldNoValue` |
| 38.2 | test | `schema/benchenv` | `TestValidateEnvironmentRecords_Paths` |
| 37.9 | test | `pkg/lang` | `TestCallEdgesComeFromCallEngines` |
| 37.3 | test | `internal/extractor` | `TestModuleSymbolOnlyWhereTheManifestNamesIt` |
| 35.8 | test | `internal/extractor` | `TestHCLChainsAreNeverEvaluated` |
| 31.3 | test | `internal/extractor` | `TestReadSimulinkModelStructureCaps` |
| 30.4 | test | `cmd/fathom` | `TestDedupeStateExpiryAndCapacity` |
| 30.2 | test | `internal/iacfacts` | `TestTerraformNodeBudgetIsTheModules` |

## Which landed change each large difference comes from

`git log 25ff9e6e0..5561283c -- <package>`. A difference is read as a code effect only when CI
(fast runner against fast runner) and the local pair agree in sign and it is larger than the
local noise above (±17 to ±102 s on the large packages).

| package | CI Δ | local Δ | commits | reading |
|---|---:|---:|---:|---|
| `pkg/lang/view` | +46 | +60 | 10 | Code. The treedelta tests (`ccab616e`, `1b9e8c1c`, `991302f2`, `1ee1500f`) and rows version 2 with the SQL kit (`35c79e06`, `abfae0b8`); `TestRowsJoinRuleGenerated` (48 s, new to the 30 s list) and `TestPropertyPinnedGoldenResultsMatchReference` (30 → 39 s). |
| `internal/iacfacts` | +68 | +7 | 10 | Likely code, inside the noise locally: ten `test(iacfacts): measure … in a fresh process` commits (HK-3) re-run a measurement in a child test process. |
| `internal/analysis/callgraph/cachemem` | +40 | +8 | 1 | Same: `86a1a4ab` measures `cache_memory` in a fresh process. |
| `cmd/fathom` (4 shards) | +157 | +182 | 5 | Five fresh-process measurements (`eb35452a`, `ea06225e`, `338b1dce`, `ff84ceea`, `b02e5f1c`), 69 lines; the shards' sum moved about 6 % while the shard plan (`scripts/test-shards.weights.tsv`) is unchanged. |
| `internal/fusion` | +67 | +51 | 9 | Inside the noise (±64 s). Candidates: `41c3e785` (unity_review in a fresh process), `85a34ab0` (Rust reader disagreements), the B1/B2 extractor fixes and epoch bump `5561283c`. |
| `internal/extractor` | +71 | +74 | 17 | Inside the noise (±102 s). 17 commits of B-series fixes with tests (1306 lines). |
| `cmd/indexbench` | +36 | +122 | 0 | Noise or its dependencies (`internal/extractor`, `internal/fusion`): no commit touches the package. |
| `internal/hclbound`, `internal/extractor/tsengine` | +90, +34 | −23, +52 | 0 | Noise: no commit touches them, and the sign disagrees. |
| `cmd/fathom-lang` | +18 | +42 | 12 | Inside the noise (±31 s): treedelta and rows v2 verbs (`ccab616e`, `0ce17808`, `cbd8502e`). |

Sum of every package line: +679 s on CI, +501 s locally, about +5.6 to +8.7 %. With four CPUs
saturated (next section), that is about +2 to +3 minutes of wall.

## Where the time goes, and the options

The test step is throughput-bound, not critical-path-bound: `go test -race -p 4` and the four
`cmd/fathom` shards run concurrently, eight processes on four vCPUs, and the sum of the step's
package lines (9428 s at the tip) is 4.3 × its wall time (2189 s). A second saved in any test
saves about a quarter of a second of gate wall; a package's length only matters once it is the
last one running. The estimates below use that ratio.

Each cause over two minutes, with options. None is implemented here; the maintainer rules.

1. **CI runner speed (a 22-minute swing between two trees three commits and 99 lines apart,
   the older one slower).** 15 of the last 28 main runs drew a
   slow runner.
   - *A change in where it runs:* pin the job to a runner class of fixed hardware (a larger
     runner label or a self-hosted runner). Saving: up to 22 min on a slow draw, about 12 min
     on average over those 28 runs. Costs runner money; the maintainer's call.
   - *No change in what is tested:* the `gate-time: host:` line (`a08bac56`) lets every later
     reading separate the runner from the code. Saving: none in time; it prevents misreads like
     this one.
2. **The test step itself (1928 s on CI's fast runner, 3106 s on the slow one; 2189 s local).**
   - *A change in where it runs:* split it into two or three CI jobs balanced by the measured
     package seconds (the summary's tables give the weights; `cmd/fathom`'s shards already
     balance by `scripts/test-shards.weights.tsv`). Estimated: two jobs bring the step to
     about 1000 s plus one extra race build (about 3–5 min) per job, saving about 10–12 min on
     a fast runner and 18–20 min on a slow one; three jobs, about 15 min on a fast runner.
   - *A change in what is tested:* move the longest single tests to a scheduled job. The six
     longest top-level tests in the test step are 1537 package-seconds (`TestPolyglotIngestHoldsModulePool`
     457 s, `TestFamilyNeverOverflowsOrCrawls` 347 s, `TestDeepNestingIsRefusedNotFatal` 247 s
     in `pkg/lang` and 147 s in `pkg/lang/cue`, `TestValidateEnvironmentRecords_NegativeShape`
     185 s, `TestRetimeCompileDB` 154 s; the perfgate test runs in its own step). Estimated
     saving: about 6.4 min of gate wall. Whether any of them rebuilds the same binary or
     regenerates the same fixture per case (which would be a no-change option) was not
     inspected in this lane.
3. **The dependency barrier before the test step (207 s local, 367 s on CI's fast runner,
   510 s on the slow one).** `test` starts only when all 21 dependencies have ended, and nine of
   them compile overlapping package sets in other modes at the same time: `vet`,
   `clean-clone-check` (a fresh clone's `go build ./...`, 307 s on CI), `stranger-check` (a
   fresh tree's `-trimpath` build, 345 s on CI), `store-purego` (146 s), `bench-l0-gate` (a
   `-race` build for a 4.6 s test, 335 s on CI), `dependency-boundaries` (a `-race
   -tags=boundarygate` build for a 108 s test, 367 s on CI), `perfgate` and `simulink-gate`
   (non-race builds of `internal/fusion` and `internal/extractor`).
   - *A change in where it runs:* run the dependencies as a CI job beside the test job.
     Saving: the barrier, about 6 min on a fast runner and 8.5 min on a slow one, less the
     setup both jobs repeat (about 2.5 min: checkout, Go cache, tools, a `fathom` build).
   - *No change in what is tested:* let `bench-l0-gate` reuse the test step's `-race` build
     (run it after `test`, or fold its three tests into the test step's package run, which
     already tests `internal/indexbench`). Estimated saving: most of its 335 s of contended
     compile, about 1–1.5 min of wall on CI. The same holds in part for
     `dependency-boundaries`, whose tag makes a separate build of `cmd/fathom-lang`.
4. **Two runs per lane push (rule 5).** For a lane branch with an open pull request the
   workflow runs on `push` and on `pull_request`. This pull request's first push: run
   47045904222 (push) tested the branch tree `ea78db7f`; run 47045945956 (pull_request) tested
   the merge with main `ea515cd8`, tree `d7fa770a`, because main had moved 22 commits. So the two runs
   tested different trees here, and the second was not a duplicate. The lane's second push
   repeated it: push run 47063679176 tested tree `9cf7adb3` and pull_request run 47063682698
   tested the merge with main `3646d415` (tree `9572c9d1`), because main moved during the
   roughly 40-minute pre-push gate. Observed: two of two pushes tested different trees. The two
   runs test the same tree only when main has not moved since the lane's last merge.
   - *A change in where it runs* (proposed, not made): `on: push: branches: [main]` plus
     `pull_request:`. A lane branch is tested once per push, as the merge with main, and main
     keeps its push run. Saving: one whole run of runner time per lane push (35–63 min); no
     wall time on the lane's critical path. A lane branch without an open pull request would
     get no CI, so the protocol's draft pull request after the first push becomes required.

Under two minutes, for the record: `build` runs four times at once (once each for
`config-audit`, `intent-index-check`, `intent-guard-check`, `record-ids-check`; 56 s on CI,
235 s on a cold local cache). `run: once` on `build` changes nothing that is tested.

## Not read here

- A tip repeat on this VM, and uncached repeats of the base (budget; see Method).
- macOS: the maintainer's gate hosts were not measured.
- The runner hardware of the 28 main runs: unknown until the host line ships.
- The instrumentation's own cost: `-json` (which implies `-test.v`) and the jq render running on
  a CPU-bound step were not measured. The CI comparison pairs an instrumented tip with an
  uninstrumented base, so the CI +679 test-seconds include any such cost.
