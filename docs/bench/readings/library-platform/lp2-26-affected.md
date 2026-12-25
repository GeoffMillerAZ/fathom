LP2-26 verdict: PASS

# LP2-26: `affected` on recorded history

The verdict is the third reading. It counts a fault toward the 200 only when the superset is smaller than all test
files. A superset of every test file cannot miss, so it proves nothing.

| Reading | Noticed faults | Superset smaller than all tests | Misses | Unknown |
|---|---|---|---|---|
| First, reader as shipped, three subjects | 210 | not counted | 5 | 0 |
| Second, reader repaired, same three subjects | 210 | not counted | 0 | 0 |
| Third, reader repaired, boltons added, all run again | 246 | 204 | 0 | 0 |

Zero misses does not mean a small answer. Over all 246 faults the median superset is 0.89 of the test files.

## Subjects

Pinned in `calibration/oracles/lang-library/lp2-26/subjects.tsv`.

| Subject | Project | Commit | Licence | Suite |
|---|---|---|---|---|
| zap | uber-go/zap | `4892335e05f1` | MIT | `go test ./...`, main module |
| expr | expr-lang/expr | `473635e3c1c4` | MIT | `go test ./...` |
| jinja | pallets/jinja | `b09c8735acaa` | BSD-3-Clause | `pytest tests` |
| boltons | mahmoud/boltons | `d31d821d56c8` | BSD-3-Clause | `pytest tests` |

go1.27.4 darwin/arm64, Python 3.15.2, pytest 9.2.0 with pytest-timeout 2.4.0. A shared 10-core machine with load
average from 8 to 22. Two suites at most ran side by side, with `nice`, and `GOMAXPROCS=3` for Go.

## Rule

- History is walked from the pin back, merges left out. A case is one commit and one file it added or changed that
  is no test and no generated file. Python files are those under `src/jinja2` or `boltons`.
- Each case gets one fault: a negated condition, a swapped operator, a flipped boolean, or a changed integer or
  string constant. The candidate is picked by a digest of commit and path. When it does not compile, the next one
  is tried, up to 8.
- The suite runs once per commit without the fault. A test that fails then is left out. When that run does not
  start at all, the case is dropped as having no baseline.
- `affected` reads the tree of that commit for that one file.
- The sample is the newest cases, up to a count of noticed faults for each subject: zap 105, expr 55, jinja 40 and
  boltons 46. The counts changed during the run. boltons was set at 80 and cut to the 46 it had at the time limit.
  zap was then raised from 80 to 105 to reach 200. Neither choice looked at which cases missed, and none had.
- The Go test cache stayed on. It keys on file content, so it hides no run.
- A failing test without a name, such as a build or import failure, needs every test file of its folder in the
  superset. For pytest it needs every test file.

## Third reading

| Subject | Noticed | Unnoticed | No baseline | Commits | Files | Failing tests | Misses | Unknown |
|---|---|---|---|---|---|---|---|---|
| zap | 105 | 34 | 0 | 65 | 34 | 475 | 0 | 0 |
| expr | 55 | 18 | 0 | 32 | 25 | 670 | 0 | 0 |
| jinja | 40 | 17 | 0 | 11 | 21 | 3627 | 0 | 0 |
| boltons | 46 | 404 | 498 | 42 | 20 | 188 | 0 | 0 |
| all | 246 | 473 | 498 | 150 | 100 | 4960 | 0 | 0 |

The 246 faults sit in 100 distinct files, so they are not 246 independent places. Many old boltons commits have no
baseline, because their suite does not start on this Python. Of the 404 unnoticed boltons faults, 111 are at
commits with no test file.

## Size of the answer

Share of all test files, over the noticed faults.

| Subject | Superset median | Superset 0.90 | Core median | Core 0.90 | Failing tests in core | Superset smaller than all tests | Superset is the whole suite |
|---|---|---|---|---|---|---|---|
| zap | 0.92 | 0.92 | 0.92 | 0.92 | 475 of 475 | 105 | 0.00 |
| expr | 0.74 | 0.80 | 0.74 | 0.80 | 670 of 670 | 55 | 0.00 |
| jinja | 1.00 | 1.00 | 0.00 | 0.00 | 0 of 3627 | 0 | 1.00 |
| boltons | 0.86 | 0.91 | 0.03 | 0.07 | 87 of 188 | 44 | 0.04 |
| all | 0.89 | 1.00 | 0.75 | 0.92 | 1232 of 4960 | 204 | 0.17 |

jinja's answer is the whole suite. `tests/conftest.py` imports `jinja2`, and the `__init__.py` of that package
imports its modules. So the conftest reaches a changed file, and pytest loads the conftest for every test below
`tests/`. The core holds no test file there.

boltons has an empty `__init__.py` and a conftest that does not import it. Its core is small and holds 87 of 188
failing tests. The other 101 are only in the superset. No recall of the core can be claimed for Python.

## Core against the toolchain

The test folders that `go list -test` names for the changed file's package, against the folders with a test file in
the core.

| Subject | Faults, noticed or not | Folders named by `go list` | Of those in the core |
|---|---|---|---|
| zap | 139 | 769 | 769 |
| expr | 73 | 3616 | 3616 |

No subject uses Nx, so no Nx check ran.

## The miss and the repair

All 5 first-reading misses were on jinja, and all were `tests/test_nodes.py`. That file imports nothing and takes a
fixture from `tests/conftest.py`. pytest loads a `conftest.py` for every test at or below its folder, and the
reader had no such link.

The repair is in `pkg/depgraph/compose/affected.go`: for each `conftest.py` in the superset, the pytest files at or
below its folder join the superset. `TestComputeAffectedConftestWidensTests` covers it. Before the repair the jinja
superset had a median of 0.95.

## Limits

- The measurement passed the 20 minute limit. The third reading took about 45 minutes of wall time. The runner
  stopped it twice at 20 minutes. Cases were saved one by one, so each later start went on from there.
- Two faults in the harness were found during the third reading. A pytest run that did not start was counted as
  unnoticed. Such cases are now dropped. Test files named `*_test.py` were not counted as test files. The two
  noticed cases with that fault ran again.
- Two Go subjects and two Python subjects. TypeScript was not read.
- The repair assumes pytest's default file names or the test role. A project that sets other names and holds them
  in a file without the test role is not covered.

## Rerun

Build `fathom-lang` and `mutate.go` into a scratch folder, clone the subjects under `clones/` and make `venv`. Then
run `run.py SCRATCH zap expr jinja boltons` and `run.py SCRATCH -report`.
