# HK-3 reading: tests that measure process-wide or load-sensitive quantities (2026-12-02)

Lane: issue #334 (gate health). Base: `6b08a224`. This reading is the inventory the lane's
rule 1 asks for, and records which tests the lane repaired and which it left, with the reason.

## Why

`testing.AllocsPerRun`, `runtime.ReadMemStats` (`TotalAlloc`, `HeapAlloc`, `HeapInuse`) and
process CPU (`getrusage(RUSAGE_SELF)`, `processCPUTime`) count **every goroutine in the
process**. In a race shard a goroutine an earlier test left running (a background typed-edge
pass, an abandoned read, a server's keep-alive) is billed to the measured call, so a bound
that holds alone fails under whole-gate concurrency on a change that cannot have caused it.

## Remedy

Each repaired test now begins (after any `-short` or platform skip) with

```go
if !runAlone(t) {
	return
}
```

`runAlone` (one `isolated_test.go` per package, the shape of `cmd/fathom/hookguard_test.go`'s
`TestNoHookRPCOutlivesItsDescriptorBudget`) re-runs exactly `t.Name()` (subtests included) in a
fresh copy of the test binary with `FATHOM_ISOLATED_TEST=<name>`, fails the parent with the
child's output when the child fails, and also fails when the child never ran the test (a
`-test.run` that matches nothing would otherwise pass silently). In the child only that test
runs. Every bound, fixture, assertion, test name and package (so shard membership) is
unchanged; no bound was raised; no product code changed.

Bite proof: each repaired test was run with a temporary change that made the measured call do
more (extra allocations, a 1 GiB allocation, a retained leak, a CPU spin) and every one failed
through the subprocess (the pull request body carries the output). The change was removed.

## Inventory A — process-wide allocation, heap and CPU readings

Class key: **isolated (HK-3)** = repaired in this lane by fresh subprocess; **already isolated**;
**repaired elsewhere** (brief rule 2); **widen nothing** = left as is, reason given.

| Test | File | Measures | Bound | Class |
|---|---|---|---|---|
| TestDoctorFactsGuardWalkReusedByPrefix | cmd/fathom/doctor_daemon_facts_test.go | AllocsPerRun of the guard dead-scope check, 20 guards vs 1 | twenty ≤ 4 × one | isolated (HK-3) |
| TestDoctorPythonReviewRound/hostile_for_chains_stay_linear | cmd/fathom/doctor_python_test.go | TotalAlloc of one hostile 64 KiB hook scan | ≤ 64 MiB | isolated (HK-3) |
| TestConsoleBudgets | cmd/fathom/console_test.go | process CPU of a warm page render (best of 3) | ≤ 150 ms CPU (and ≤ 250 KiB) | isolated (HK-3) |
| TestEditHookPre_FreshnessRefresh_P50Under150ms | cmd/fathom/edithook_pre_freshness_bench_test.go | p50 process CPU of `edit-hook --pre` with a real refresh, 20 runs | ≤ 150 ms CPU | isolated (HK-3) |
| TestStatuslineCPUTimeP95AtMost100ms | cmd/fathom/statusline_test.go | p95 process CPU of a status-line run, 200 runs; subtest: wall time against a hung daemon | ≤ 100 ms CPU; budget + 2 s wall | isolated (HK-3) |
| TestPolicyForLoadsProjectOnlyWhenExcludePacksIsWritten | internal/techpack/filter_test.go | AllocsPerRun of PolicyFor | ≤ 500 | isolated (HK-3) |
| TestChildWriteTrackerCountsSampledChildren | internal/tenancy/childwrites_test.go | AllocsPerRun of Observe | 0 | isolated (HK-3) |
| TestLadder_LateSampleEscalatesAndSamplerZeroAlloc | internal/tenancy/ladder_test.go | AllocsPerRun of SampleHost and a ladder step | 0 | isolated (HK-3) |
| TestUnityReviewNonUnityAllocationBound | internal/fusion/unity_review_test.go | AllocsPerRun of the non-Unity pass | ≤ 16 | isolated (HK-3) |
| TestByteEstimatesTrackTheHeap | internal/graphmemo/budget_test.go | HeapAlloc deltas vs the registry's estimates | 0.8× to 2.5× | isolated (HK-3) |
| TestSymbolProjectionAllocationBound | internal/store/sqlite_symbolnodes_test.go | TotalAlloc, direct vs observation projection | ≤ 85 % | isolated (HK-3) |
| TestSymbolProjectionCapacityAllocationBound | internal/store/sqlite_symbolnodes_capacity_test.go | TotalAlloc, hinted vs unhinted scan | ≤ 85 % | isolated (HK-3) |
| TestComputeReusesResolvedGraph | internal/analysis/reviewkey/graph_reuse_test.go | AllocsPerRun, shared vs private graph | < 85 % | isolated (HK-3) |
| TestIndexAllocationReducesAllocations | internal/analysis/callgraph/index_allocation_test.go | AllocsPerRun, candidate vs baseline index | candidate < baseline | isolated (HK-3) |
| TestCloneBothPruneAvoidsDiscardedCopies | internal/analysis/callgraph/clone_both_test.go | AllocsPerRun, candidate vs baseline prune | candidate < baseline | isolated (HK-3) |
| TestCachedCallGraph_SequentialChurnDoesNotLeak | internal/analysis/callgraph/cachemem/cache_memory_test.go | HeapInuse after 300 misses vs after fill | ≤ 2× | isolated (HK-3) |
| TestCachedCallGraph_ConcurrentMissesDoNotLeak | internal/analysis/callgraph/cachemem/cache_memory_test.go | HeapInuse after herd rounds vs after fill | ≤ 2× | isolated (HK-3) |
| TestBudgetedResultNoRemarshalCascade | internal/mcp/budgeted_cascade_test.go | TotalAlloc per under-budget result | < 64 KiB per call | isolated (HK-3) |
| TestReviewDiffBudgetAvoidsEnvelopeDecode | internal/mcp/review_budget_test.go | TotalAlloc of the envelope cap | ≤ 8 × payload | isolated (HK-3) |
| TestReviewDiffReusesMemoGraphAndTypedEdges | internal/mcp/review_memo_test.go | AllocsPerRun, shared vs base impact graph | < 85 % | isolated (HK-3) |
| TestSymbolContextNavigationAllocationBound | internal/mcp/symbol_context_graphs_test.go | AllocsPerRun, context vs full navigation | ≤ 65 % | isolated (HK-3) |
| TestVerifyPlanDemandAllocationBound | internal/mcp/verify_plan_demand_test.go | AllocsPerRun overhead of verify_plan | ≤ 4000 | isolated (HK-3) |
| TestBindingNeverEvaluatesRepositoryExpressions | internal/iacfacts/hcl_hostile_test.go | TotalAlloc of a hostile binding | ≤ 64 MiB | isolated (HK-3) |
| TestLookupAtTheManifestBoundStaysUnderTheCeiling | internal/iacfacts/catalog_harden_test.go | TotalAlloc of one catalog lookup | < MaxFactBytes | isolated (HK-3) |
| TestIaCCatalogLargestBlobHoldsOneFactUnderTheCeiling | internal/iacfacts/catalog_test.go | TotalAlloc per lookup | < MaxFactBytes; ≤ 1 MiB per attribute | isolated (HK-3) |
| TestReadMemoizedValuesAreChargedWhenBuilt | internal/iacfacts/values_budget_test.go | TotalAlloc before refusing | ≤ 128 MiB | isolated (HK-3) |
| TestReadCloudFormationSubRefsDoNotDouble | internal/iacfacts/read_refs_test.go | TotalAlloc (and a 10 s wall `within`) | ≤ 16 MiB | isolated (HK-3) |
| TestReadCloudFormationSubRepeatedDefinitionIsMergedOnce | internal/iacfacts/read_refs_test.go | TotalAlloc (and a 20 s wall `within`) | ≤ 128 MiB | isolated (HK-3) |
| TestReadValuesAreBoundedInAll | internal/iacfacts/read_refs_test.go | TotalAlloc before refusing | ≤ 128 MiB | isolated (HK-3) |
| TestReadTerraformLocalIsClassifiedOnce | internal/iacfacts/read_refs_test.go | TotalAlloc | as in the test | isolated (HK-3) |
| TestReadCloudFormationConditionRefsAreCharged | internal/iacfacts/bounds_recheck_test.go | TotalAlloc before refusing | ≤ 512 MiB | isolated (HK-3) |
| TestReadPulumiNameLookupIsConstantTime | internal/iacfacts/read_cpu_unix_test.go | process CPU | ≤ 5 s × raceSlowdown | isolated (HK-3) |
| TestReadTerraformOverridesAreNotQuadratic | internal/iacfacts/read_cpu_unix_test.go | process CPU, override vs plain | ≤ 2 × parse + 0.5 s | isolated (HK-3) |
| TestALongNumberLiteralReadsAsTextAndIsNoTemplateValue | internal/iacfacts/numbers_print_test.go | process CPU | ≤ 5 s × raceSlowdown | isolated (HK-3) |
| TestSuspectDoesNotScanEveryErrorPerAttribute | internal/iacfacts/read_notes_unix_test.go | process CPU vs its parts | ≤ 3 × parts + 1 s | isolated (HK-3) |
| TestReadTerraformOverridesUnderOneSegmentAreNotQuadratic | internal/iacfacts/read_notes_unix_test.go | process CPU, override vs plain | ≤ 2 × parse + 0.5 s | isolated (HK-3) |
| TestPulumiSecretFlagIsAskedOncePerEntry | internal/iacfacts/secret_memo_unix_test.go | process CPU, 40,000 keys vs 1 | ≤ 4 × control + 1 s | isolated (HK-3) |
| TestObligationsCallAllocationFlatInCorpusSize | pkg/client/obligations_alloc_test.go | TotalAlloc per obligations call, 600 vs 60 files | ≤ 1.5×; ≤ 2 MiB | isolated (HK-3) |
| TestListAllSymbolsUsesProjectionAllocationBound | pkg/client/symbol_projection_test.go | AllocsPerRun of ListAllSymbols | ≤ 1 | isolated (HK-3) |
| TestHelmTemplateRepeatedAndWideMappingsAreLinear | pkg/lang/reports_test.go | TotalAlloc (and 60 s / 20 s wall `within`) | ≤ 256 MiB | isolated (HK-3) |
| TestChartDependencyThatRepeatsAKeyIsNotDecoded | pkg/lang/yamlmerge_test.go | TotalAlloc (and 30 s `within`) | ≤ 200 MB | isolated (HK-3) |
| TestRepeatedAndWideYAMLMappingsAreLinear | pkg/lang/yamllinear_test.go | TotalAlloc (and 60 s / 20 s / 10 s `within`) | ≤ 256 MiB | isolated (HK-3) |
| TestChartFieldHoldingAMappingIsCheapToRefuse | pkg/lang/yamlalias_test.go | TotalAlloc (and 30 s `within`) | ≤ 200 MB | isolated (HK-3) |
| TestNoHookRPCOutlivesItsDescriptorBudget | cmd/fathom/hookguard_test.go | process CPU + RPC wait per hook; goroutine count | descriptor budget × 0.1 + 250 ms | already isolated |
| TestReadSimulinkModelHeapBound | internal/extractor/simulink_heap_test.go | child peak RSS and CPU | as in the test | already isolated (child per fixture) |
| TestFamilyNeverOverflowsOrCrawls / TestFamilyChild | internal/hclbound/family_test.go | wall time per shape, in a child | familySlow 5 s | already isolated |
| TestTypedEdges_PerformanceGate | internal/fusion/perfgate/typedcalls_perf_cpu_unix_test.go | CPU ratio (self + children) | ≤ 10× | already isolated (only test in its package; own non-race gate step) |
| TestMapPointerCostsNothingWithoutMapsAndBoundedCPUWith | cmd/fathom/maphooks_test.go | AllocsPerRun of a map-hook firing over 3,000 rows | no maps ≤ 1,000; with maps ≤ 180,000 | repaired elsewhere |
| TestCwdDedupeCommitsAfterDelivery | cmd/fathom/hookdedupe_test.go | the stand-in daemon's answer inside the hook deadline | shipped deadline (4 s budget) | repaired elsewhere |
| TestDarwinHostSampleZeroAlloc | cmd/fathom/host_darwin_test.go | AllocsPerRun of the darwin host sampler | 0 | widen nothing — darwin-only; this lane's VM cannot run or bite-prove it (follow-up for a darwin lane) |
| TestTypedPassLogLabelsProcessHeap | internal/fusion/typedpass_heap_test.go | process heap during a pass | ≥ the 64 MiB the pass holds | widen nothing — a lower bound; other goroutines can only raise it |
| TestScavengerLogsReleasedAndFootprint | cmd/fathom/scavengelog_test.go | log text over a fake memory reader | — | widen nothing — no real reading |
| TestRSM2… (vb40offline CPU p50/p95) | internal/semantic/vb40offline_test.go | process CPU | logged, never asserted | widen nothing |
| kit assignment test (AllocsPerRun 1000) | agentic-kit upstream `kits/assignment-kit/assignment_test.go` at pin `9950526963e2a773ac8bec8ec564d4a12a4a1aeb` (held in the mirror at base `6b08a224`) | AllocsPerRun | as in the kit | widen nothing — vendored kit (`task sync-kit` overwrites edits); an upstream contribution |

## Inventory B — wall-clock bounds and short deadlines against in-process servers

Not repaired in this lane (ceiling, below). Class: **CPU** = the test's purpose is cost, so its
wall bound would become a CPU bound measured in a fresh process; **subprocess** = a liveness
check (a deadline or timeout must be met), which gets its own subprocess; bounds of 10 s or
more on in-process work are low risk. "loopback" = an httptest or fake daemon.

| Test | File | Measures | Bound | Class |
|---|---|---|---|---|
| TestLinksDeadlineDisclosesStalledParser | cmd/fathom-lang/links_test.go | a.go read before the ctx ends | ctx 2 s | subprocess |
| claim-check verdict tests (6, via claimCheckRepo) and claimcheck_history (3), hooks_unknown (2), hooks_observe (1) | cmd/fathom/claimcheck*_test.go, hooks_unknown_test.go, hooks_observe_test.go | hook-log / git read inside the budget | claimCheckBudget widened to 10 s | subprocess (low risk) |
| TestCompileLayerLongRunNeverAnswersEmptyBody | cmd/fathom/compile_longrun_test.go | write-deadline lift before rpcWriteTimeout | 300 ms | subprocess |
| TestObligationsVerb_DefaultIsWhatServingServes, _WithholdsWhatServingWithholds | cmd/fathom/console_knowledge_test.go | MCP call to the console fixture | client 10 s | subprocess (low risk) |
| TestConsoleNow_PlansHeadlineNeverWaitsOnVerification | cmd/fathom/console_proof_test.go | wall time of GET / | 10 s | subprocess (low risk) |
| TestRefactorReportBoundedPool | cmd/fathom/console_refactor_pool_test.go | wall time with a hung git; real-git range | 5 s; 10 s | subprocess |
| TestObservations_UnreadableFileNamedEverywhere | cmd/fathom/console_truth_test.go | loopback report | client 5 s | subprocess |
| TestDecideDegradesToOneDisclosedLine (429/529 subtests) | cmd/fathom/decide_degrade_test.go | loopback 429/529 before the ctx ends | ctx 300 ms | subprocess |
| TestDerivedCommitsGitDeadlineAndRetry | cmd/fathom/derivedoutcome_deadline_test.go | wall time with a hung git | 5 s | subprocess |
| TestDoctorSlowCheckHasNamedTimeout | cmd/fathom/doctor_channels_test.go | local step inside 3/4 of the ctx | ctx 1 s | subprocess |
| doctor_phaseo binding / readiness / guard / scaffold tests (11) | cmd/fathom/doctor_phaseo_test.go | fake daemon answers | client 2 s | subprocess |
| TestDoctorFailsWhenItsOwnServiceRootIsGone | cmd/fathom/doctor_serviceroots_test.go | fake daemon answers | client 2 s | subprocess |
| TestClaimMomentVerify_RefusesAbsentAnchor | cmd/fathom/edithook_claim_test.go | verify_plan answer | client 2 s | subprocess |
| TestHookCallTimeoutIsWhatTheHookHasLeft | cmd/fathom/edithook_deadline_test.go | elapsed between two clock reads | 500 ms | subprocess |
| TestCandidatesWithDaemon_CachesAcrossCalls | cmd/fathom/identcache_test.go | first call resolves | client 2 s | subprocess |
| TestDaemonServiceIndexedUsesMetaProbe | cmd/fathom/indexed_test.go | probe answers | client 5 s | subprocess |
| TestInitStopsWaitingWhenDaemonReportsIngestFailed, TestInitIngestRunDoneOKAndUnknown, TestInitIngestPastBudgetWithoutRunWaitsForIndexed | cmd/fathom/init_ingestrun_test.go | ingest answers; wall time | 5 s; 10 s | subprocess |
| TestRunSCIPProducerStopsAtItsDeadline | cmd/fathom/init_scip_test.go | kill of a hung producer | 10 s | subprocess (low risk) |
| TestInitIngest_SlowFirstIngestWaitsForIndexed | cmd/fathom/init_slowingest_test.go | indexed inside pollFor | 5 s | subprocess |
| TestPostCommitRefreshBypassesTheEditBreaker; TestPostCommitEnqueuesRefresh; TestPostCommitNotIndexedNamesOnboarding; TestPostCommitWaitRunsTheIngestTool; TestPostCommitWaitNamesAnIngestStillRunning; TestPostCommitHookRefusalIsReported | cmd/fathom/postcommit*_test.go | loopback answers | 2 s to 5 s | subprocess |
| TestPromptHook_FindingsCountLine, _ZeroFindingsSilent | cmd/fathom/prompthook_findings_test.go | loopback answers | 8 s (shipped) | subprocess (low risk) |
| TestFetchSymbolFile_OnlyExactOrMarkedCaseFold; TestFetchSymbolDefGoFieldIsNotASecondDefinition | cmd/fathom/prompthook_o1114_test.go | loopback answers | client 2 s | subprocess |
| TestPromptHook_SlowDaemonReturnsWithinBudget | cmd/fathom/prompthook_test.go | fast file's answer inside the shared deadline | 300 ms | subprocess |
| TestReadOutlineHintOnlyForWholeReadsOfLongUneditedSourceFiles | cmd/fathom/readouthint_test.go | wall time of a blocked join (20 ms deadline) | 5 s | subprocess |
| TestDaemonJoinMissNamesTheDeadline ("a slow daemon" subtest) | cmd/fathom/readouthook_daemonjoin_test.go | server notices the client leave | < 1 s | subprocess |
| TestPromptHookRoutesIssueShapesToLocalize; TestPromptHook_RouteLineBands | cmd/fathom/route_issue_shape_test.go, routeline_test.go | one deadline shared by every case | 5 s total | subprocess |
| TestServeMCPURLForwardsToTheDaemon; TestServeMCPURLAnswersEveryRequestWhenTheDaemonIsDown | cmd/fathom/servemcp_front_test.go | forward answers; wall time against a dead daemon | 5 s; 20 s | subprocess |
| TestRunStopHook_SourcesBusyIsAdvisory; TestMergeObligations_CarriesSkippedCoverage | cmd/fathom/sourcesbusy_hooks_test.go | loopback answers | 2 s | subprocess |
| TestStopHookScanCostIsIndependentOfPlanCount; TestStopHookVerify_EmptyPartialOneCall; TestRunStopHook_AdvisoryAndBlock | cmd/fathom/stophook*_test.go | loopback answers | client 2 s | subprocess |
| TestTestRunCallsRunToTheHookDeadline | cmd/fathom/testrunhook_deadline_test.go | test_impact answers | ctx 3.5 s | subprocess |
| TestVerifyViaHTTP_OverlongAnswerFallsBackToDefault; TestVerifyViaHTTP_CompletesElidedAnswers | cmd/fathom/verify_declared_budget_test.go, verify_elided_test.go | loopback verify | client 10 s | subprocess (low risk) |
| TestExtractProtoRPCReturnsForAFileCutAtABracket | internal/analysis/inventory/protoguard_test.go | guarded parse | 20 s | CPU (low risk) |
| TestDocNodeSetIsNotQuadratic | internal/extractor/docnode_index_test.go | 200k sets | 5 s | CPU |
| TestTOMLLocatorIsLinear | internal/extractor/tomllocator_test.go | 39,900 lookups | 5 s | CPU |
| TestParser_GuestBudgetBoundsPathologicalParse; TestEngine_HardBackstopAbandonsRunawayCall | internal/extractor/tsengine/tsengine_test.go | parse / backstop wall time; recovery parse under ParseTimeout | 30 s; 10 s | subprocess |
| TestTSExtractor_PathologicalInputRecovery | internal/extractor/tsextract_test.go | warm and recovery extracts inside ParseTimeout | 300 ms; 10 s | subprocess |
| TestIngest_TSEngineFaultCountedAndRecovered | internal/fusion/tsfault_test.go | good.js inside ParseTimeout | 300 ms | subprocess |
| TestEnrichTypedEdges_NoGoModule | internal/fusion/typedcalls_test.go | wall time with go/packages children | 10 s | subprocess (low risk) |
| hclbound `within` tests (6) | internal/hclbound/bound_test.go | guarded parses | 20 s × raceSlowdown | CPU (low risk) |
| TestTransportClassifiesOutcomes; TestClassScopedRefusalDoesNotSilenceTheDaemon | internal/hookguard/breaker_test.go | loopback under a 4 s hook deadline | 4 s | subprocess (low risk) |
| TestHookDeadlineContextAndHeader | internal/hookguard/deadline_test.go | elapsed before the header | 4 s | subprocess (low risk) |
| TestDeadlineHeaderIsTheShorterOfHookAndCallCap | internal/hookguard/rpcdeadline_test.go | elapsed before the server reads; 500 ms client call | ~1 s; 500 ms | subprocess |
| TestBindingPastItsDeadlineIsRefusedWithAReason | internal/iacfacts/binding_deadline_test.go | read under a 40 ms deadline at GOMAXPROCS(1) | 40 ms; 10 s drain | subprocess |
| iacfacts `within` tests (binding_recheck4, pulumi_case, pulumi_recheck5, read_bounds ×4, read_recheck4, read_refs ×2, FuzzReadTemplates seeds) | internal/iacfacts/*_test.go | guarded reads | 10 s to 60 s | CPU (low risk) |
| TestReadTerraformModuleDoesNotOpenALinkToAFIFO | internal/iacfacts/read_notes_unix_test.go | no block on a FIFO | 10 s | subprocess (low risk) |
| TestPayloadReplay | internal/indexbench/replay_test.go | replay ElapsedMS | max(10 × budget, 1 s) | CPU |
| TestSymbolContextColdGraphAnswersPartial | internal/mcp/cold_graph_test.go | partial before the ctx ends | 4 s | subprocess |
| TestSymbolContextAnswersAmbiguousNameWithoutTheGraph; TestSymbolContextUnknownBuildCostAnswersPartialAtOnce | internal/mcp/cold_resolve_test.go | wall time of cold answers | 5 s (ctx 12 s) | subprocess |
| TestVerifyPlanAnswersADeclinedBuildAsItsStagePartial | internal/mcp/decline_partial_test.go | decline before the ctx | 600 ms | subprocess (low risk) |
| TestVerifyPlanFirstCallAfterIngestAnswers | internal/mcp/verify_plan_deadline_test.go | partial before the ctx | 5 s | subprocess |
| TestVerifyPlanFileOnlyDoesNotLoadGraph; TestVerifyPlanSpecOnlyKeepsSnapshotAndScanSemantics; TestVerifyPlanMixedAndGoneStillWaitForGraph | internal/mcp/verify_plan_demand_test.go | calls inside a shared ctx | 2 s | subprocess |
| TestVerifyPlanGraphFallbackReadsUnknown | internal/mcp/verify_plan_fallback_test.go | ungated build finishes | ctx 5 s | subprocess |
| TestRunReturnsTheResult; TestRunRecoversAPanic; TestDeadlineAbandonsAndCountsUntilItReturns; TestTheCountSettlesUnderRacingDeadlines | internal/readlimit/readlimit_test.go | trivial work before Run's deadline; drain poll | 1 s; ~2 s | subprocess |
| TestTrustedGitReadCancelsRunningProcess | internal/recordids/recordids_test.go | git child cancelled | 3 s | subprocess |
| TestRefresh_FailureRecordedWithoutWaiter | internal/refresh/refresh_test.go | LastFailure poll | ~1 s | subprocess |
| TestObligationsRerankDeadlineIsTheCeilingMinusItsJoins | internal/semantic/rerankdeadline_test.go | rerank starts before a real 2 s ctx | 2 s | subprocess |
| TestProtoProvidesReturnsForAFileCutAtABracket | internal/syslink/protoguard_test.go | guarded parse | 20 s | CPU (low risk) |
| TestExtractReturnsByTheDeadlineAndSaysSo; TestAbandonedReadsPastTheCapStartNothingAndRecover; TestCloseDoesNotWaitForAnAbandonedRead; TestCloseDoesNotWaitForAnAbandonedTreeSitterRead | pkg/lang/deadline_test.go | Extract / Close wall time; a read under ReadDeadline 100 ms | 1 s to 10 s; 100 ms | subprocess |
| pkg/lang `within` tests (guards ×3, yamlalias TestChartAnchorsThatRepeatAKeyAreNotDecoded, yamlmerge TestYAMLMergeGraphsCostTheSizeOfTheDocument) | pkg/lang/*_test.go | guarded reads | 20 s to 120 s | CPU (low risk) |
| TestCloseWaitsForExtractionsInFlight | pkg/lang/route_test.go | Close returns after release | 10 s | subprocess (low risk) |
| FuzzReadFile (seeds) | pkg/lang/iac/fuzz_test.go | wall time per read | 5 s + 5 s | CPU |
| TestDeadlineAndBusy; TestPanicIsTheReadsFailureAndEchoesNothing | pkg/lang/iac/guard_internal_test.go | read returns at a 30 ms deadline; drain; panic recovered | 5 s; 1 s | subprocess |
| TestLX4TreeWorkerPoolIsBounded; TestLX4TreeAbandonsBlockedInventoryOnCancellation; TestLX4TreeStopsAfterCanceledMetadata | pkg/lang/view/tree_test.go | workers reach a barrier; return after cancel | 1 s to 3 s | subprocess |

Excluded from B (load cannot make them fail): lower bounds (refresh stagger ≥ 100 ms, mcp
arrival latency ≥ 2 s / 40 s); negative windows that assert nothing happens; tests whose
deadline is the input and is expected to fire (hung git, blocked builds, pre-cancelled
contexts); tests against a closed or dead daemon whose result does not depend on an answer;
hang guards of 30 s or more (`waitSafety`, 30 s clients and contexts); and logged-only timings.
Many further hook, status-line and gate-preflight tests run against fake daemons under the
shipped deadlines (hook TimeoutSec − max(1 s, 20 %), status line 500 ms,
gatePreflightVerifyCap 3 s, claimCheckBudget 200 ms where not widened) and carry the same
exposure as TestCwdDedupeCommitsAfterDelivery; they are not enumerated one by one.

## Ceiling

The lane repaired the 43 rows of Inventory A marked isolated (HK-3), in 13 packages. Inventory B was not repaired here:

- A fresh subprocess removes another test's goroutines from a process-wide reading, but not
  machine load from a wall-clock bound: under whole-gate concurrency every package's binary
  competes for the same CPUs, so moving a liveness test into its own process does not change
  whether a short deadline is met. B's liveness rows need a design ruling (a deadline that
  scales with measured load, an injected clock, or a dedicated serial gate step), not a
  mechanical isolation.
- B's cost rows (`within`, 5 s to 120 s wall) would become CPU bounds measured in a fresh
  process. That is one helper change per package (`within` in pkg/lang, iacfacts, hclbound)
  plus a bite proof each; it is the next lane's first step. Most carry ample headroom today.
- TestDarwinHostSampleZeroAlloc needs a darwin host to repair and bite-prove.
