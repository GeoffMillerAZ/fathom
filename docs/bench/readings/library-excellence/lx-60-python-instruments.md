DEP-M2 leaves 102 FastAPI files incomparable. The COV Python proof has a stale Pyright driver digest.

# LX-60 · Python dependency truth instruments

**The repaired DEP-M2 instrument grades all 223 complete files. The COV
Python development proof reproduces its frozen result with the reviewed
Pyright driver.** The two gaps above describe the LAND-60 baseline.

## DEP-M2 direct dependencies

The test invokes the reviewed declarative from-list mode of the pinned
CPython 3.13.17 ModuleFinder adapter. The original default trace still
supplies the historical COV observation. The two modes select the same
1,314 files, and all 156 previously graded native rows match byte-for-byte.

| Direct reading | Selected | Native truth | Complete | Complete without native truth | B1–B3 |
|---|---:|---:|---:|---:|---|
| LAND-60 with the default adapter | 1,314 | 156 | 223 | 102 | Fail, fail, pass |
| Repaired declarative adapter | 1,314 | 457 | 223 | 0 | Pass, pass, pass |

The 301 additional native rows are all from FastAPI. They cover its
102 formerly incomparable complete files. The repaired reading found
zero missing, wrong or inconclusive complete-file bindings and zero
extras across 634 comparable repository edges. The relocated native
trace matched the first trace. [Original DEP-M2 reading](../dependency-edges/dep-m2.md)

## Frozen COV development proof

The earlier driver digest
`a8366f24b2b86ef0cde923cb0bdef1c09442f1eef958508791eb30f93607bd77`
is reproduced at `174b7652f`. The first drift is `b7e83fdb1`.
The subsequent exit-isolation changes through `e6266dd5d` use an
opt-in mode for classifying a native tool exit. The development driver
runs with classification disabled.

The reviewed current driver has SHA-256
`fdd36dc403711bd761088bf5008ae48446d24275fbde184be6a6420ffcf016a1`.
The two driver versions produced the same report over all 1,314
public development graph rows, SHA-256
`46b257f418f45d6b1722a43e38f4985dd1e6eefad21eb0794c507f3d29a1ca9f`.
The replay verified Pyright 1.1.408, Node v26.12.0 and all 5,257
pinned distribution files. Synthetic controls exercised native
exit, wrapper failure, missing launch, signal and partial output.

The original development-only observation was reconstructed with
the historical `bd043bd6` harness and accepted only after its SHA-256
matched
`5c3824904768cd1f4a5c1ec9389d08014e720e29f59c66747aa13a4b7d20e719`.
The two public checkout arms produced identical native evidence.
B1–B3 passed. File completeness went from 121 to 223 of 1,314.
All 102 gains were graded. Closure completeness was 116 in both runs,
with zero extras across 343 comparable edges. The summary reproduced
the exact `62c07131c` receipt SHA-256
`e5f887d6bba91a623988c61d6fcc3d38af48f38c4648a283ecdb8a5556b88879`.

## Reproduce

Use clean, physically distinct copies of the three public DEP-M2 pins,
pinned CPython and the verified Pyright cache. Point the DEP-M2 corpus
variables at the primary and relocated directories. Point
`FATHOM_COV_PYTHON_ARMS` at their parent named `development`, and
`FATHOM_COV_PYTHON_BASELINE` at the frozen
`development-python-observations.json` above. Set the interpreter and
cache paths through the existing test variables. DEP-M2 uses an
existing evidence directory and the COV test creates a fresh one.

```sh
FATHOM_DEPS_PYTHON_READ=1 FATHOM_COV_PYTHON_DEVELOPMENT=1 \
  go test -race -count=1 -timeout=20m -v ./pkg/lang/deps \
  -run '^(TestPythonDependencyReading|TestCOVPythonFromListDevelopment)$'
```
