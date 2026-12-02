CEILING: LX-45 same-file (C1) is under the 20 percent floor in Go (14.4) and Python (14.6); imported (C2) clears it (Go imported-package 43.9, Python imported-file 62.9). Nothing is built in this lane.

# LX-45 name neighbors: census before build

LX-45's note counts before it builds: per ring 1 language, on the development pool, how many native call pairs
each name-match strategy could reach at all. Under the floor (N_same or N_imp below 20 percent of N_native) that
strategy is not built for that language. The ruling for this lane is census only: no reader, view or CLI
change. This reading is the count and the code that produced it (`calibration/oracles/lx-neighbors/`); the
frozen counts are `lx-45-census-<language>.json` beside it.

## Count (development pool, native oracle, definition grain)

| Language | Subjects | Oracle | N_native | N_same | share | N_imp | share | same-file floor | imported floor |
|---|---|---|---:|---:|---:|---:|---:|---|---|
| go | spf13/cobra 40b5bc14, cli/cli 45ffa3c6 | scip-go 0.2.7, go1.27.3 | 13,928 | 2,004 | 14.4% | 6,121 | 43.9% (imported-package) | **under** | holds |
| python | fastapi 864b569c, flask 22d92470 | scip-python 0.6.6, CPython 3.13 venv | 4,452 | 652 | 14.6% | 2,799 | 62.9% | **under** | holds |

Every counted cell holds the sample minimum (at least 300 pairs) on its own; the floor and the minimum are
separate checks and the floor decides. Per subject:

| Subject | N_native | N_same | N_imp |
|---|---:|---:|---:|
| spf13/cobra | 1,536 | 343 (22.3%) | 97 (6.3%) |
| cli/cli | 12,392 | 1,661 (13.4%) | 6,024 (48.6%) |
| fastapi | 3,439 | 545 (15.8%) | 2,570 (74.7%) |
| flask | 1,013 | 107 (10.6%) | 229 (22.6%) |

Where the rest of N_native goes (pooled pairs neither rule takes):

| Reason | go | python |
|---|---:|---:|
| callee in the caller's file, every call written qualified (`s.Save()`, `self.f()`) | 1,273 | 189 |
| callee in the caller's file, the bare name defined more than once there | 7 | 19 |
| callee in a directly imported file or package, the name defined more than once across them | 1,885 | 219 |
| callee in another file the caller does not import directly (Go: same package, other file; Python: re-exported through a package `__init__`, or reached through a typed receiver) | 2,638 | 565 |
| written name differs from the callee's (an import alias) | 0 | 9 |

Counted and reported outside the floor (call sites, not pairs):

| Site class | go | python |
|---|---:|---:|
| callee outside the index (dependency, standard library) | 0 | 8,395 |
| callee a local (closure, parameter) | 715 | 1,356 |
| no enclosing definition (module or package level) | 38 | 1,042 |
| oracle-blind: `name(` outside comments and strings with no occurrence (approximate lexical count) | 25,881 | 1,404 |

Go's oracle-blind count is large because scip-go 0.2.7 writes no occurrence at a call to a function outside the
module in this VM (`fmt.Errorf`, a dependency's methods), so the Go census has no external call sites: those calls
read as blind, as do Go's predeclared calls (`len`, `append`), which have no symbol (deficit list). None of them
can enter N_native, whose callee must be defined in the index.

## Decision at the floor

- C1 `same-file`: not built in Go or Python. The count fails the floor in both; the floor is not lowered.
- C2 `imported-file` (Python) and `imported-package` (Go): the floor holds. Building it is a later row and stays
  gated as the note says: Python waits for a direct-edge census of the library's own reader that is not vacuous
  (R4), Go waits for LX-13 (dependency admission).
- C3 `tree-name` has no floor in the note; nothing is counted for it here.
- The LX-R2 trigger holds for find-only use: LX-10 is landed and LX-4a is landed; LX-4b and LX-4c are open, so a
  neighbor surface built on find alone is the only one the trigger admits.

## Method

- A pair is (caller definition, callee definition) as the index resolves the call. The caller is the narrowest
  index definition whose enclosing range holds the call; the callee must be a definition in the index (not a
  namespace, parameter or type parameter). A call is a reference whose written name is followed by `(` (Go type
  arguments `[..]` allowed). A constructor or accessor is named as it is written (`new K(` calls K).
- `bare` (E3): no `.`, `->` or `::` before the written name on its line. `qualified` otherwise.
- N_same: some call of the pair is bare, the callee is in the caller's file, and the caller's file has exactly
  one index definition with the written name.
- N_imp: the callee is outside the caller's file and is the only index definition with the written name across
  the files the caller's file imports directly (Go: across the packages it imports). Import truth is the
  oracle's: the definitions the index resolves the references on the file's import statements to. Re-exports are
  not followed.
- Pairs count once whatever their site count; sites are in the JSON.
- Pools: `calibration/corpus.d/go.yaml` and `python.yaml` repos (Go's holdout is outside the shard). The indexes
  were taken in scratch outside the repository with the pinned recipes (scip-go C-R11 flags; scip-python
  `run.sh` with the subject's dependencies in a venv). The command never runs a tool, uses the network or git.

## Not counted yet

TypeScript, JavaScript, Java, C, C++, C# and Rust are not in this section; later sections add the languages this
run reaches, and each one it does not reach is named with its reason.

## Bars

No bar is read here: the census grades nothing. B1 to B6 apply to the later candidate rows. No holdout was
opened; one is owed per bar cell (B6, D4).
