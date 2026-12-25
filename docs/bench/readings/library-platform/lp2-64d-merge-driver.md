# FAIL: LP2-64d, `splice` as a git merge driver

LP2-64d verdict: FAIL

The driver turns 13 of 66 conflicted merges clean. 12 of them build and pass `go vet`. One does not build.
No merge git finishes alone gains a conflict (198 tried). 53 of 66 merges (80%) stay in conflict.

## The bar

| | Bar | Measured |
|---|---|---|
| Projects, none graded by LP2-64b | at least 3 | 5 |
| Qualifying merges git leaves in conflict in a Go file | at least 60 | 66 |
| Merges from conflict to clean | at least 8 | 13 |
| Driver-clean merges that fail to build or add a vet finding | 0 | **1** |
| Clean merges that gain a conflict | 0 | 0 of 198 |
| Share left in conflict | published | 53 of 66 merges, 104 of 121 Go files, 136 of 153 files |

## The failure

beego/beego, merge `654d87b2108d`. It does not build at `pkg/infrastructure/logs/conn.go:22`. The committed merge builds.

- One side moved `pkg/logs` to `pkg/infrastructure/logs` and removed the package `pkg/common`.
- The other side added an import of `pkg/common` to `conn.go`.
- Only one side changed the bytes of `conn.go`, so git moved it without calling any driver. People fixed it in the commit.
- Git alone conflicts in two other files, `alils/alils.go` and `es/es.go`, so it stops there.
- The driver finishes both, so nothing stops the merge and the broken import goes through.

`splice` reads one file and cannot see this. The cookbook recipe says to build and test every merge. The row's bar still fails.

## Why files stay in conflict

`splice` was run again on the three stages of each of the 121 Go files git alone leaves in conflict.

| `splice` says | Files |
|---|---|
| merged | 17 |
| changed-twice | 51 |
| one side removed the file | 20 |
| removed-and-changed | 13 |
| order-changed | 6 |
| package-changed | 5 |
| absent-side | 3 |
| gap-changed | 3 |
| import-conflict | 1 |
| credential_in_output | 1 |
| result-does-not-parse | 1 |

The driver resolves 17 Go files, the same count `splice` merges. The `git merge-file` fallback resolves none of them.

## Projects

All five are under the MIT or Apache-2.0 license. Heads are in `pins.json`.

| Project | Conflicts tried | Qualify | To clean | Left | Clean merges tried |
|---|---|---|---|---|---|
| helm/helm | 15 | 13 | 3 | 10 | 40 |
| beego/beego | 15 | 14 | 1 | 13 | 38 |
| urfave/cli | 15 | 13 | 6 | 7 | 40 |
| jackc/pgx | 14 | 14 | 2 | 12 | 40 |
| gogf/gf | 14 | 12 | 1 | 11 | 40 |

## Method

The code is `calibration/oracles/lang-library/lp2-64d/replay.py`. `cases.json` is the list, written before the run.
`results.json` holds the outcome of each case that ran.

- The list: merges under each pinned head, newest first, with two parents and a `go.mod`. Per project, at most 60 that
  `git merge-tree` leaves in conflict in a `.go` file, and at most 40 clean ones where both sides changed one `.go` file.
- The sample: conflicts were taken from the projects in turn until the 20-minute limit ended the run. 73 of 176 ran.
- A conflict qualifies when the committed merge passes `go build ./...` and `go vet ./...` loads and type-checks, offline.
- Each case is replayed twice with `git merge --no-commit` of the recorded parents, with git alone and with the driver.
  The driver script and its two setup lines are read from the cookbook.
- A driver-clean tree is built when it differs from the tree of git alone. A vet finding the committed merge has too is
  not counted.
- All 198 clean merges gave the same tree with and without the driver, so none of them was built.
- git 2.98.0, go 1.27.4, `GOTOOLCHAIN=local`. Modules of each tree were downloaded before its offline build.

## What changed during the run

- The first list had helm/helm, apache/dubbo-go, ipfs/kubo and beego/beego. A trial that stopped at 3 qualifying merges
  showed that the dubbo-go and kubo merges it tried do not build, and that builds were slow. The two were replaced by
  urfave/cli, jackc/pgx and gogf/gf. The trial had run the driver on 3 qualifying conflicts, all in helm and beego.
  Those results were kept. It had also run the driver on clean merges, including dubbo-go and kubo ones, with no gain.
  The results of the two dropped projects were removed.
- The measurement took longer than the 20-minute limit: the trial, one run stopped at the limit, and a second start for
  the clean merges that were left. The case times of the kept cases alone sum to 26 minutes.

## Not shown

- Only `go build` and `go vet` of the root module. No tests ran, so a merge that builds may still behave wrong.
- Whether a resolved file equals what people committed was not compared.
- Rebase and cherry-pick with the driver were not tried.

## Replay

```sh
python3 -I replay.py WORK_DIR list     # clones the pins, rewrites cases.json
python3 -I replay.py WORK_DIR run
python3 -I replay.py WORK_DIR report
python3 -I replay.py WORK_DIR reasons  # with fathom-lang from WORK_DIR/bin on PATH
```

`run` stops at 70 qualifying conflicts and has no time limit of its own.
