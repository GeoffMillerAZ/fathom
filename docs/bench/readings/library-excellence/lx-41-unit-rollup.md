LX-41 verdict: PENDING (count committed before build; the bars are read after the build)

# LX-41 unit rollup for Go packages and modules (bundle 1)

## 1. Count before build (C1, with C2, C3 and C6 as sizes)

Taken before any product code, on main at 7bcab194, in a scratch directory outside the
tree. The LX-40 reading and its instrument are not on main, so the selection comes from
the pins and the `deps` verb output is read directly.

Subjects. Go: the three registered Go pins of `lx-49-sql-kit.md` and `lx-1-evidence.json`,
every tracked `.go` file: spf13/cobra v1.9.1 (`40b5bc14`, 36 files), cli/cli v2.69.0
(`45ffa3c6`, 737 files), prometheus/prometheus v3.9.1 (tag `64088ce2`, commit `9ec59baf`,
618 files): 1,391 files. JavaScript and TypeScript: the frozen selections of
`calibration/oracles/deps-tsjs/pins.json` (eslint, openlayers, webpack: 1,508 files;
fp-ts, rxjs, react-bootstrap, headlessui: 1,224 files; each selection SHA-256 matches its
pin). Python: `calibration/oracles/deps-python/pins.json` (fastapi, flask, attrs: 1,314
files).

### C1 Go, bundle 1 (gates this lane)

Share of the 1,391 files that rules 2 and 3 of the note place in a `go-package` or a
`go-test` unit: a regular `.go` file not starting with `.` or `_`, in no directory named
`testdata` or `vendor` or starting with `.` or `_`, under a `go.mod`.

| subject | files | go.mod | go-package | go-test | file unit | decided |
|---|---|---|---|---|---|---|
| go/cobra | 36 | 1 | 19 | 17 | 0 | 36/36 = 100.0% |
| go/cli | 737 | 1 | 445 | 292 | 0 | 737/737 = 100.0% |
| go/prometheus | 618 | 4 | 382 | 236 | 0 | 618/618 = 100.0% |
| **go** | 1,391 | 6 | 846 | 545 | 0 | 1,391/1,391 = 100.0% |

Decision at the floor: C1 is 100.0% of 1,391 files, over the 20 percent floor and the
300-file minimum. Bundle 1 is built.

### C2 Go, input to D2 (size only)

`fathom-lang deps -trust-unmeasured go` over every tracked `.go`, `go.mod` and `go.sum`
file of the three subjects. A file's closure follows its `file` edges (same-package
`build-input` and the `go.mod` `config-ref`), never a directory (F17-R4). Allowed stoppers:
a `directory-dependency` and an `unsupported-construct` whose raw path ends in `_test.go`.
The LX-40 instrument is not on main, so this is the `deps` output read directly.

| measure | cobra | cli | prometheus | go |
|---|---|---|---|---|
| closure, `go.mod` read as a file (no reader: `unmeasured-reader`) | 0/36 | 0/737 | 0/618 | 0/1,391 = 0.0% |
| closure, `go.mod` and `go.sum` taken as leaves | 0/36 | 20/737 | 22/618 | 42/1,391 = 3.0% |
| own file only | 0/36 | 104/737 | 71/618 | 175/1,391 = 12.6% |

The first stopper outside the allowed set is `unsupported-construct` on a target-suffixed
or constrained non-test file of an imported or own package (for example cli's
`pkg/iostreams/console_windows.go`, charged to 365 importers), then `external-unpinned`
and `unresolved-alias`. Untrusted, the share is 0 by construction (`pkg/lang/deps/result.go`).

### C3 JavaScript and TypeScript, B2 (size only)

| dialect | selected files | nearest `package.json` has a string name | distinct nearest manifests | nameless |
|---|---|---|---|---|
| javascript | 1,508 | 1,508/1,508 = 100.0% | 3 | 0 |
| typescript | 1,224 | 1,224/1,224 = 100.0% | 4 | 0 |

The selections hold 7 nearest manifests against a minimum of 200: C3 has no population
at its minimum, and B2 needs a wider manifest pool before it is counted.

### C6 Python, B6 (size only)

1,314/1,314 = 100.0% of the selected `.py` files sit under a `pyproject.toml` with a
`[project]` name (fastapi 1,175, flask 83, attrs 56; 6 `pyproject.toml` files).

C4 and C5 are skipped by ruling.

### K2 cohort registered before grading

The three subjects hold 6 `go.mod` files, under K2's minimum of 10. Added before grading:
kubernetes/kubernetes v1.37.1 (`f78e7223`), already pinned in
`calibration/corpus.d/go-mod.yaml`, read with that shard's sparse patterns (every
`go.mod`, `go.sum`, `go.work`, `go.work.sum`).

Toolchain for K1 and K2: go1.26.3, the go-mod oracle's pin on main
(`calibration/oracles/README.md`). The go1.27.4 of the LX-40 reading is not on main and
is not used.
