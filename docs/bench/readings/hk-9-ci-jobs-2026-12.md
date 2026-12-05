HK-9 verdict: MET 30.0 min, 25.4 min, 28.1 min (median 28.1, bar 35; largest 30.0, bar 45)

# HK-9 reading: the Linux gate as parallel jobs (2026-12-05)

Lane: issue #434, pull request #435. The HK-5 reading
(`docs/bench/readings/hk-5-gate-time-2026-12-03.md`) put the one-job Linux gate's test step at
1,928 to 3,106 s behind a 367 to 510 s barrier of other steps; the last five runs on main took
46 to 66 minutes. This lane runs the same gate as four jobs and one aggregator. Nothing tested
changes.

## Layout

| job | runs | timeout |
|---|---|---|
| `steps` "gate steps (Linux)" | `task validate:unleased TEST_PART=none`: every dependency step, `build` once, the test step a no-op | 60 min |
| `test` "gate tests shards (Linux)" | `task test TEST_PART=shards`: the grammar-audit vet line and the `cmd/fathom` shards (one race build, four shards) | 60 min |
| `test` "gate tests pkgs:1 (Linux)" | `task test TEST_PART=pkgs:1`: part 1 of the other packages, `go test -race -p 4` | 60 min |
| `test` "gate tests pkgs:2 (Linux)" | `task test TEST_PART=pkgs:2`: part 2 | 60 min |
| `validate` "task validate (Linux)" | needs `steps` and `test`, `if: always()`, `scripts/ci-aggregate.sh` over `toJSON(needs)` | 60 min |

`commit-messages` is unchanged. The packages are split by `scripts/test-pkgs.sh` with the
planner of `scripts/test-shards.sh`, from the test step's `ok` lines of main's run 47445624410
(`scripts/test-pkgs.weights.tsv`; 194 measured packages, the rest weigh the median): 108 and 107
packages, 5,439 and 5,439 measured test-seconds.

## Method

- **Runs.** Three `pull_request` runs of the new workflow on the pull request head `7329131`
  (the workflow commit), the second and third started by closing and reopening the draft pull
  request after the previous run finished. Merge commits: run 1 and run 2 `ef749bd94`, run 3
  `4b3dfae0c` (GitHub re-created the merge on reopen; both merge `7329131` into main
  `74dedaada`).
- **Wall time** is the run's `created_at` to the aggregator job's `completed_at`. Queue time is
  a job's `started_at` minus its `created_at`. The host line is each job's own
  `gate-time: host:` line.
- **The tree measured and the final tree.** Runs 1 to 3 measured the tree at the workflow
  commit `7329131`. The fourth run, 47480709477, measured the final tree `77d78ac`: `7329131`
  plus this reading and the HK-9 plan row (documents only on top). The bar is read on runs 1
  to 3, as fixed; the fourth is given beside it and does not change the verdict.

## Runs

| run | merge commit | wall | verdict |
|---|---|---:|---|
| 47468143104 | `ef749bd94` | 1,802 s (30.0 min) | green |
| 47471900965 | `ef749bd94` | 1,521 s (25.4 min) | green |
| 47474334249 | `4b3dfae0c` | 1,685 s (28.1 min) | green |
| 47480709477 (run 4, final tree) | `03d35f375` | 1,428 s (23.8 min) | green |

Run 4 per job (queue s / duration s / host): steps 2 / 584 / AMD EPYC 9V74; shards 2 / 484 /
AMD EPYC 9V45; pkgs:1 2 / 1,096 / AMD EPYC 9V45; pkgs:2 2 / 1,416 / AMD EPYC 9V45; validate
1 / 8. Test-step wall: shards 341 s, pkgs:1 948 s, pkgs:2 1,253 s; `build` ran once in `steps`;
no job saved the Go cache.

Per job (queue s / duration s / host):

| job | run 1 | run 2 | run 3 |
|---|---|---|---|
| steps | 1 / 651 / AMD EPYC 9V74 | 2 / 564 / AMD EPYC 9V74 | 1 / 507 / AMD EPYC 9V45 |
| shards | 2 / 785 / AMD EPYC 7763 | 2 / 519 / AMD EPYC 9V45 | 2 / 716 / Intel Xeon Platinum 8573C |
| pkgs:1 | 2 / 1,771 / Intel Xeon Platinum 8573C | 2 / 1,407 / AMD EPYC 9V74 | 1 / 1,673 / Intel Xeon Platinum 8573C |
| pkgs:2 | 2 / 1,669 / AMD EPYC 9V74 | 2 / 1,507 / AMD EPYC 9V74 | 1 / 1,247 / AMD EPYC 9V45 |
| validate | 2 / 9 | 2 / 10 | 2 / 8 |

Every runner had 4 CPUs. Test-step wall from each job's gate-time summary: shards 562, 370 and
516 s (the race build 135, 91 and 128 s of it); pkgs:1 1,477, 1,239 and 1,484 s; pkgs:2 1,391,
1,344 and 1,092 s. The rest of each job, about 3 to 5 minutes, is checkout, the Go cache
restore, the pinned tools and the fathom binary.

**Go cache.** No job saved it. Every job restored the same 2.09 GB cache
(`setup-go-Linux-x64-ubuntu26-go-1.27.3-d78a2127…`) on a primary-key hit, and setup-go's post
step said "Cache hit occurred on the primary key …, not saving cache" in all four gate jobs of
every run.

**The bar.** Median 28.1 minutes (bar 35), largest 30.0 (bar 45): met. With the fourth run
(the final tree) beside them, the median of the four is 26.7 minutes (1,603 s, the mean of
1,521 and 1,685 s) against 28.1 for the three, and the largest is still 30.0; the verdict does
not change. Three runs are a small
sample against runners that varied by a factor of 1.7 in the HK-5 reading, and each job draws
its own runner: the three runs drew five CPU models across their twelve gate jobs. The critical
path is a package part in every run (pkgs:1 twice, pkgs:2 once); the shards job finished 12 to
16 minutes before it.

## Conservation

- **Steps.** The `steps` job's gate-time table lists all 21 dependency steps of
  `validate:unleased` and `build`, each with runs 1, and no `test` step. The deps line is
  unchanged (`cmd/fathom/intentexport_test.go` reads it).
- **`build` once.** `run: once` on the task. Main's run 47445624410 recorded `build` with runs
  4; this branch's local pre-push gate and every `steps` job recorded runs 1.
- **The vet line** runs only when TEST_PART is unset or `shards` (one job).
- **Packages.** pkgs:1 108 and pkgs:2 107 packages, plus four shard lines, is the 219 package
  lines of the local gate's test step on the same commits. `scripts/test-pkgs_test.sh` proves
  the parts are disjoint and their union is the formula's output, on a fixture and on the tree;
  it passed in the `steps` job of every run.
- **Shards.** 2,698 tests in 4 shards in every run and in the local gate.
- **Coverage.** `scripts/ci-jobs_test.sh` (in scripts-check) passed in every run: the jobs cover
  none, shards, pkgs:1 and pkgs:2 exactly once, every gate job keeps the pinned tools, fathom on
  PATH, TMPDIR, GOFLAGS and FATHOM_TEST_SHARDS_TIMEOUT, every test job prints its skips and
  summary under `if: always()`, and `validate` needs every job but `commit-messages`.
- **Same flags and wrappers.** The jobs run the same `test` task lines: `go test -race -p 4`
  under `scripts/scratch-home.sh` and `scripts/temp-path-canary.sh`, `CGO_ENABLED=1`, the shards
  through `scripts/test-shards.sh`.

## Skips

The three test jobs printed 103 skipped top-level tests, the same list in all three runs. The
local pre-push gate (this container, on `31b5949`, the tree before the workflow commit) skipped
156 in its test step. 98 are in both. The differences come from the machines, not the split:

- 58 local only: the container runs as root, so the tests that need an unreadable,
  unstattable, unwritable or foreign-owned path skip there and run on the non-root runner
  (`TestCompilationCacheRefusesADirectoryAnotherUserOwns`, `TestMountReadOnly*`, the
  `*Unreadable*` tests and the like), plus `TestCheckWiringDrift` and
  `TestConsoleSearchFindsFuturesInFamily`, which skip on this machine's wiring.
- 5 CI only: `internal/mcp`'s ripgrep tests (`TestSearchRipgrep*`, `TestSearchEnvFile_RefusedBothEngines`,
  `TestSearchIgnore_FathomignoredDir_RefusedBothEngines`): this container has `rg` on PATH and
  the runner image (ubuntu-26.04, the image of main's one-job runs) evidently does not. The
  one-job workflow printed no skip list, so its skips cannot be compared directly.

No test was added to a skip list.

## Red probe

Pull request #437 ("HK-9 red probe, do not merge", "Probe for #434"), branch
`claude/hk-9-red-probe` = `7329131` plus one commit adding a test that fails on GitHub Actions to
`internal/promql` (a pkgs:2 package) and one to `cmd/fathom`. Run 47472417625: job 145523899582
(shards) and job 145523899879 (pkgs:2) failed on `TestHK9RedProbe`, pkgs:1 and steps passed, and
the aggregator, job 145531621931, failed: `ci-aggregate: test failure`,
`ci-aggregate: FAIL (not success: test)`. Both failing jobs printed their skips and gate-time
summary and the advisory `scripts/test-boundary.sh` line. The pull request is closed; the probe
commit is on no other branch.

## Not done

- Planning `cmd/fathom` across all three test jobs (out of scope). The shards job ends 12 to
  16 minutes before the longer package part, so moving about a third of the package seconds into
  it would bring the parts near (shards + pkgs) / 3, roughly 17 to 20 minutes of test step, about
  5 to 8 minutes off the wall; not needed for the bar.
- Sharing a build between jobs, a larger runner, any test moved or retimed: none.
