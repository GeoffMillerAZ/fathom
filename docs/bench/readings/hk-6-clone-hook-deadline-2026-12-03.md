# HK-6 reading: tests whose assertion needs work to finish inside a sub-second budget (2026-12-03)

Lane: issue #408 (gate health). Base: `ea515cd8`. This reading is the inventory the lane's
rule 1 asks for: every `cmd/fathom` test whose assertion needs a real subprocess or real file
system work to finish inside a wall-clock budget under one second, and what the lane does
with each.

## The budget on the path `testsToRunLine` takes

`testsToRunLine` (`cmd/fathom/edithook_teststorun.go`) opens one context with
`wait := testsToRunWait` (`var testsToRunWait = 300 * time.Millisecond`), cut further by
`hookCallTimeout(testsToRunReserve, testsToRunWait)` only when a hook guard's deadline is
nearer. Inside that one context it runs, in order:

1. `reachIdentity` → `lookupIdentityCached`: the identity cache file read and write, then
   `lookupIdentity` (`worktree.RootForPath`, then the in-process registry or `GET /identity`)
   and, for a clone, `refreshCloneIdentity`, which runs `git rev-parse HEAD` and the clone
   fold's other `git` subprocesses (`gitro.Output`) under the same context;
2. `fetchBlastReach` (one `blast_radius` call through `testRunHTTPClient`);
3. `testsRanAtTree`, which with `[hooks] test_run` on reads the hook log and the tree's
   `git` keys (`fillTestRunRowKeys`).

When any of that is still running at 300 ms the row reads `missed:deadline` and the line
`tests: not computed (deadline)` (`daemonMissReason`). That is the product's behavior and it
does not change. `TestCloneHookReachAndFreshness` resolves a real clone, so step 1 forks
`git` inside the 300 ms; under whole-gate load it read `missed:deadline` at 303 ms and 305 ms.

The budget is already a package-level variable, and the package already has the seam's test
helper: `widenTestsToRunWait(t)` (`cmd/fathom/edithook_teststorun_test.go`) sets
`testsToRunWait = time.Minute` and restores it with `t.Cleanup`. **No product edit is needed**
(brief rule 6): with the helper unused, behavior is byte for byte today's.

## Method

Every sub-second budget in `cmd/fathom` product code was listed (`grep` for
`time.Millisecond` outside `_test.go`). In a scratch worktree of the base, each budget that
bounds a call (not a poll interval, a floor or a reserve) was set to 1 ms, and the whole
`cmd/fathom` package ran once (`go test -count=1 ./cmd/fathom`). A test that fails with its
budget at 1 ms is one whose assertion needs the work inside that budget to finish in time; a
test that sets the budget itself (a widening helper) is not reached by the probe and is listed
from the source. The budgets probed:

| Budget | Default | File |
|---|---|---|
| `testsToRunWait` | 300 ms | `cmd/fathom/edithook_teststorun.go` |
| `claimCheckBudget` | 200 ms | `cmd/fathom/claimcheck.go` |
| `pinStageBudget` | 250 ms | `cmd/fathom/edithook_pin.go` |
| `readOutlineHintEditBudget`, `readOutlineHintDeadline` | 300 ms, 150 ms | `cmd/fathom/readouthint.go` |
| `daemonJoinCap` | 250 ms | `cmd/fathom/readouthook_daemonjoin.go` |
| `readoutJoinBudget` | 300 ms | `cmd/fathom/readouthook_joins.go` |
| `statuszGitDeadline` | 200 ms | `cmd/fathom/statusz_root.go` |
| `blastRadiusTimeout` (const) | 500 ms | `cmd/fathom/edithook_blast.go` |
| `refreshTimeout` (const) | 400 ms | `cmd/fathom/edithook_pre.go` |

Not probed, with the reason: `hookCallFloor` and the `min*` floors (they only raise a
budget); `testsToRunReserve`, `daemonJoinReserve`, `postEditReserve` (they cut a budget only
under an active hook guard; with none, as in a direct call, they cut nothing); `bindRetryInitialBackoff`,
`daemonStopPoll`, `mapIndexPoll`, the census step and the front's 200 ms retry (poll
intervals, not budgets); `readoutHookCeiling`, `consolePlansPortfolioWait` and the 1.5 s
thread client (not under one second).

Seven `TestConsole*` tests also failed in the probe worktree; they fail there identically with
every budget restored and pass in the repository checkout, so they are an artifact of where the probe
worktree lives, not of a budget, and are left out.

## Inventory

Class key: **repair here** = an answer test, repaired in this lane through the existing seam;
**already safe** = the test (or its helper) already widens the budget it needs, or sets it on
purpose to pin the miss; **cost test, keeps its bound** = the test is about the time itself.

| Test | File | Budget it depends on | What it is for | Class |
|---|---|---|---|---|
| `TestCloneHookReachAndFreshness` | `cmd/fathom/reach_clone_test.go` | `testsToRunWait` 300 ms (clone identity `git` subprocesses, identity cache files, in-process reach) | the answer: a clone's tests-to-run line and freshness note | **repair here** |
| `TestPostEditDedupeIncludesTestsToRun` | `cmd/fathom/hookdedupe_test.go` | `testsToRunWait` 300 ms (identity cache files and two loopback round trips through the whole post-edit hook, three times) | the answer: the tests-to-run addition rides the post-edit dedupe | **repair here** |
| `TestTestsToRunLineNamesReachingTestsAndARecipe` | `cmd/fathom/edithook_teststorun_test.go` | `testsToRunWait` (widened to 1 min; its deadline subtest sets 50 ms against a held daemon) | the answer, and the named miss | already safe |
| `TestTestsToRunObserveComputesWithoutInjecting` | `cmd/fathom/hooks_observe_test.go` | `testsToRunWait` (`widenTestsToRunWait`) | the answer in observe mode | already safe |
| `TestTestsToRunObserveLogsOutputCap` | `cmd/fathom/hooks_observe_budget_test.go` | `testsToRunWait` (`widenTestsToRunWait`) | the answer's logged cap | already safe |
| `TestTestsToRunUnindexedRootIsSilent` | `cmd/fathom/hooks_unknown_test.go` | `testsToRunWait` (`widenTestsToRunWait`) | the answer for an unindexed root | already safe |
| the 7 tests calling `widenClaimCheckBudget` | `cmd/fathom/claimcheck_test.go`, `cmd/fathom/claimcheck_history_test.go`, `cmd/fathom/hooks_observe_test.go`, `cmd/fathom/hooks_unknown_test.go` | `claimCheckBudget` 200 ms (widened to 10 s) | the answer | already safe |
| `TestStopClaimCheckWindowOffAndBudget` | `cmd/fathom/claimcheck_test.go` | `claimCheckBudget` set to 0 | the over-budget skip | already safe |
| the 6 tests calling `pinRepo` | `cmd/fathom/edithook_pin_test.go` | `pinStageBudget` 250 ms (widened to 1 min, guard scale 30) | the answer | already safe |
| `TestCommitPinSkipsSilentlyOverBudget` | `cmd/fathom/edithook_pin_test.go` | `pinStageBudget` set to 0 | the over-budget skip | already safe |
| the 2 tests calling `widenReadOutlineHintBudgets` | `cmd/fathom/readouthint_test.go` | `readOutlineHintEditBudget`, `readOutlineHintDeadline` (widened to 1 min) | the answer | already safe |
| the 30 tests calling `readoutHookEnv` | `cmd/fathom/readouthook*_test.go` and others | `readoutJoinBudget` 300 ms (widened to 1 min) | the answer | already safe |
| `TestDaemonJoinMissNamesTheDeadline` / fast daemon | `cmd/fathom/readouthook_daemonjoin_test.go` | `daemonJoinCap` (widened to 1 min) | the answer | already safe |
| `TestDaemonJoinMissNamesTheDeadline` / slow daemon | `cmd/fathom/readouthook_daemonjoin_test.go` | `daemonJoinCap` 250 ms: the identity round trip (a stat and one loopback `GET /identity`, no subprocess) must reach the held daemon inside it | the named miss and the ceiling it stays inside | cost test, keeps its bound |
| `TestStatuszForRootNeverReadsUnknownAsZero` | `cmd/fathom/statusz_root_test.go` | `statuszGitDeadline` 200 ms (widened to 1 min) | the answer | already safe |
| `TestEditHookPre_FreshnessRefresh_P50Under150ms` | `cmd/fathom/edithook_pre_freshness_bench_test.go` | `refreshTimeout` 400 ms (the refresh round trip) and its own P50 < 150 ms | the cost: the refresh's latency | cost test, keeps its bound |

`blastRadiusTimeout`, `claimCheckBudget`, `pinStageBudget`, the two outline-hint budgets,
`readoutJoinBudget` and `statuszGitDeadline` at 1 ms failed no test in the probe run.

## What the lane does

- `TestCloneHookReachAndFreshness`, `TestPostEditDedupeIncludesTestsToRun`: call
  `widenTestsToRunWait(t)` first. Every assertion, fixture and name is kept.
- A new budget test pins the default (`testsToRunWait == 300 ms`) and the miss on the clone
  path: a transport that blocks until the test releases it, a budget of a few milliseconds,
  and the `missed:deadline` row and `tests: not computed (deadline)` line.
- The bite (seam at 1 ms) and the load reading (200 runs under `-race` with every core busy,
  repaired and base) are in the pull request.
