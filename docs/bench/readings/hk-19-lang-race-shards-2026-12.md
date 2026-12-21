# HK-19 · cmd/fathom-lang race shards

T231, T232, T234 and T238 governed the measurement at 678df104c220417f6aeb4e9a874a808b9b522041. The T238 signal probe reproduced three shard-only failures with inherited ignored SIGINT and passed them with default SIGINT. The measured candidate restores default SIGINT before each shard exec.

| Run | Top-level tests | Passed | Skipped |
| --- | ---: | ---: | ---: |
| R8a language whole-package race | 417 | 410 | 7 |
| R8b fathom parent shards | 2712 | 2706 | 6 |
| R8c measured language shards | 417 | 410 | 7 |
| R8d measured fathom shards | 2712 | 2706 | 6 |
| R8e first language comparison | 417 | 410 | 7 |
| R8e second language comparison | 417 | 410 | 7 |

The original language names, terminal outcomes and committed weight names agree exactly across R8a, c and both e runs. Each set contains 417 names. The two CLI sets' package-qualified records are separate from dependency-boundaries. In R8d each of the 2,712 binary-listed non-benchmark names has one terminal event and the six skipped names equal the parent skips. In the measurement and both comparisons the Go build and module caches stayed shared at the same paths as R8a. All seven opt-in writer variables were unset and no shard started with -update-golden.

Language skips: TestClosureNativeAgreement, TestLX42F206Oracle, TestLX42TreeDeltaOracle, TestLX43ReviewPool, TestLX43bReverseCensus, TestRollupNativeGoList, TestSQLKitCorpusSQLite.

Fathom skips: TestExportAppkitNavigationPreview, TestExportAppkitObservationPreview, TestExportAppkitPreview, TestHelperDaemonIgnoresSIGTERM, TestProcListenerPIDFindsThisProcess, TestThisRepoStanzaStaysPlainWhileItsChannelIsUnwired.

| Local full gate shard seconds | 1 | 2 | 3 | 4 |
| --- | ---: | ---: | ---: | ---: |
| cmd/fathom | 263.845 | 283.981 | 215.766 | 235.109 |
| cmd/fathom-lang | 139.282 | 144.205 | 139.900 | 145.070 |

All four language shards met the 540 s bar and 300 s hold threshold. The longest remaining package was github.com/geoffmilleraz/fathom/pkg/lang at 488.179 s. The measured test step took 1168.1 s against 1292.2 s on exact parent 4cd1e369cf5b534f5062a295d5e1cd2e092009e1. The measured gate log SHA-256 is 99e251e203660c64f36ed5fb6e813a90f35ed5bb14913e99d47e44abef43936c.

The separate T241 landing validation checks the exact tree with this reading and the plan box. It supplies no timing, weights or R8 evidence. The Linux follow-up is due after landing.

HK-19 verdict: PASS

HK-19 Linux: MET. CI run 50778362874, job 156698100094, 417 covered tests across four shards. All seven workflow jobs passed.

Linux skipped: TestClosureNativeAgreement, TestLX42F206Oracle, TestLX42TreeDeltaOracle, TestLX43ReviewPool, TestLX43bReverseCensus, TestRollupNativeGoList, TestSQLKitCorpusSQLite.

Local skipped: TestClosureNativeAgreement, TestLX42F206Oracle, TestLX42TreeDeltaOracle, TestLX43ReviewPool, TestLX43bReverseCensus, TestRollupNativeGoList, TestSQLKitCorpusSQLite.
