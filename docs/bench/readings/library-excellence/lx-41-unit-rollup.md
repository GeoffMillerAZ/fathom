LX-41 verdict: PASS for bundle 1 (K1 347/347, K2 45/45, K4 10,000/10,000 trees); K3 has no population under the untrusted reader; the plan row stays open

Bundle 1 (Go packages, Go test units, Go modules, files, rollup arithmetic) is built as
`fathom-lang rollup` and meets its three runnable bars at 100 percent. The plan row stays open:
see the [later readings](#6-follow-up) for D4, and LX-40 for closure. LX-52 records
the accepted specification. Go units
read complete only under the trust option, and then, re-run on main after `ea515cd8e`, 34 of
376 packages and 0 of 292 test units. That share is no longer a lower bound: since `ea515cd8e`
the reader charges no importer a target package's test files, and what stops the rest is the
reader's own typed unknowns (section 4). A later [independent public
reading](lx-41-go-public.md) reports K1 and K2 on 14 additional modules.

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

## 2. What was built (bundle 1, rules 1 to 13)

- `cmd/fathom-lang/rollup.go`, `cmdRollup`: `fathom-lang rollup [-root DIR] [-trust-unmeasured ID]
  [-max-files N] [-dependents UNIT]`. Ids are `KIND:KEY` over `go-package`, `go-test`, `go-module`,
  `file` and `ext`. The walk runs under `os.Root`, never follows a symlink (a symlink is a skipped
  path, reason `symlink`), hides version-control directories, and lists every skipped path with its
  reason (`symlink`, `not-regular`, `unreadable`, `invalid-path`, `entry-limit`, `file-limit`).
  Every read is bounded by the reader's per-file limit. The library runs no tool and uses no network.
- Rules 2 to 5: membership from the path and the package clause; a file outside them is a `file`
  unit with `excluded-directory`, `excluded-name`, `documentation-package` (the Go tool ignores
  `package documentation`), `no-go-module`, `no-module-path` (a `go.mod` read whole with no
  `module` line) or `unreadable-go-module` (a read error or the size limit). A non-Go edge
  target (for example `go.mod`) is a `file` unit with `not-go-source`.
- A `go-module` reads complete only when it holds a package or test unit and every one of them
  is complete: one with none carries `no-members`, and one whose directory rule 2 excludes also
  carries `excluded-directory`. Two directories that derive one import path (a nested `go.mod`
  naming a sibling's path, or two `go.mod` files with one module path) share its id: that
  package and test unit carry `duplicate-import-path` naming the later directory, and every
  module holding either directory lists the unit and reads incomplete.
- A unit with an `unresolved` edge (an edge rule 7 places on no unit, for example an
  in-module import of a `testdata` or underscore directory) reads incomplete with cause
  `unresolved-edge` naming the directory or file the edge pointed at: one of its
  dependencies is unknown. Its module follows through `member-incomplete`.
- Rule 6 reads each Go file's header (package clause, build lines, cgo import) and the file name's
  target suffix; a hit marks the directory's `go-package` and `go-test` incomplete and keeps the members.
- Rule 8: a skipped member, a skipped subtree holding a unit's directory or module root, or a
  skipped `go.mod`/`go.work` in a module's subtree makes the unit incomplete.
- Rules 7, 10 and 12: directory edges target the `go-package` of that directory, file edges the
  target file's unit, external and runtime edges `ext:<ecosystem>:<name>`. Counts are per (from unit,
  to unit, kind) with file edges and distinct member files; same-unit edges are `internal`, an edge
  with no unit is `unresolved`. An external unit's `pins` are the written versions only (empty for Go).
- Rules 11 and 13: units are `pkg/depgraph` units; `-dependents` is `depgraph.Dependents` over unit
  edges, so a directory is never expanded and no unit depends on a `go-test` unit. The answer
  carries `complete` and, when false, `incomplete_units`: it is complete only when every Go unit
  reads complete and no edge is unresolved (external units and non-Go file targets have no edge
  out and are not counted). That is wider than the exact reverse rule and sound: an incomplete
  unit anywhere may hide an edge into the closure, and an unresolved edge may be one. A unit
  with an unresolved edge reads incomplete (`unresolved-edge`), so `incomplete_units` counts it.
- D1: the `unit` fact in the capability table (generator, own commit); `rollup` needs `read`,
  `deps`, `unit` and is shipped. `unit` is unmeasured debt for every ring 1 dialect.

## 3. Bars

| bar | population | result |
|---|---|---|
| K1 Go packages and tests: members equal `go list -e -json ./...` GoFiles (with CgoFiles), test members equal TestGoFiles plus XTestGoFiles, `documentation-package` files equal IgnoredGoFiles, key equals ImportPath | 347 directories with a buildable file and no rule 6 condition (minimum 300): cli 254, prometheus 93, cobra 0 | 347/347 = 100.0% PASS |
| K2 Go modules: each `go.mod` module path equals `go list -e -m -json` Path | 45 `go.mod` files (minimum 10): cobra 1, cli 1, prometheus 4, kubernetes 39 | 45/45 = 100.0% PASS |
| K3 Go closures, trusted stress only | 0 unit-complete closures untrusted | no population; not run with the trust option as a pass |
| K4 arithmetic and completeness | 10,000 generated trees, seed (41, 2026), with cycles, unknowns, skipped files, subtrees, `go.work`, `package documentation` files and directory edges into excluded directories; package, test and module completeness recomputed, `unresolved-edge` included | 10,000/10,000 = 100.0% PASS |

K1 and K2 ran in `TestRollupNativeGoList` (opt-in) with go1.26.3, re-run unchanged on main after
`ea515cd8e` with the round 2 fixes (not re-run in round 3: `unresolved-edge` changes no
membership, key or module path), each subject copied to a
scratch directory, `GOWORK=off GOFLAGS=-mod=mod GOENV=off GOPROXY=off GOTOOLCHAIN=local
GOSUMDB=off` and an empty module cache. Not graded, and reported apart:

- 23 directories with a rule 6 condition (cobra 1, cli 7, prometheus 15).
- 8 directories the offline tool gave no file list for (`module lookup disabled by GOPROXY=off`):
  cobra's `doc` (its module graph needs go-md2man) and 7 packages of prometheus's two nested modules
  (`documentation/examples/remote_storage`, `web/ui/mantine-ui/src/promql/tools`). A miss of the
  oracle, not of the rollup; with a populated module cache they would be gradable.
- 0 directories with a rule 8 condition.

## 4. Unit reading on the three subjects (sizes, no bar)

Re-run on this branch after merging main at `ea515cd8e` (ordinary Go builds omit test
companions) and the round 2 fixes, and again in round 3 after merging main at `02f47aaa` with
`unresolved-edge`: no number moved. The subjects carry 0 unresolved file edges, so
`unresolved-edge` occurs 0 times and no unit changed state.

| | go-package | go-test | go-module | file | ext |
|---|---|---|---|---|---|
| units | 376 | 292 | 6 | 19 | 434 |
| complete, untrusted | 0 | 0 | 0 | 0 | 0 |
| complete, `-trust-unmeasured go` | 34 (9.0%) | 0 | 0 | 0 | 0 |

Before `ea515cd8e` the trusted reading was 11 packages (2.9%). Trusted causes: `member-incomplete`
on 342 packages, 292 test units and all 6 modules; `build-constraint` on 21 packages and 16 test
units; `target-suffix` on 9 and 7; a second package clause on 1 package. The round 2 causes and
reasons (`no-members` on a module, `excluded-directory` on a module, `duplicate-import-path`,
`no-module-path`, `documentation-package`) and the round 3 cause `unresolved-edge` occur 0
times here. The 19 file units are `go.mod` and
`go.sum` targets (`not-go-source`, not read). File edges: 17,929 across units, 3,315 internal,
0 unresolved.

The complete share is not a lower bound. Since `ea515cd8e` no file is charged a `_test.go` file
of another directory (0 such unknowns on the 1,391 files). Of the 671 incomplete non-test files,
trusted, the reader's typed unknowns are `external-unpinned` on 545 (Go external imports carry
no pin), a constrained or target-suffixed file of an imported package on 285, a constrained
file of the file's own directory on 135, `unresolved-alias` on 15 and `unbounded-glob` on 1 (a
file can carry several). Each is a real unknown, so the share is what the reader can state,
not a share that a known reader defect lowers.

## 5. Decisions applied

- D1: `unit` fact capability, generator commit; proposed decision-record text is in the pull request.
- D2: not in this lane; `pkg/lang/deps/go.go` and every Go reader file are unchanged here. Main's
  `ea515cd8e` has since removed the test-file charge, and section 4 is re-run on it.
- D3: membership built now, gated on C1, K1 and K2.
- D4: the LX-41 plan row text is amended as proposed.
- Toolchain: go1.26.3 (the go-mod oracle's pin); go1.27.4 is not used.

## 6. Follow-up

- Bundle 1 did not report cycles over unit edges. The graph library now provides
  `depgraph.StronglyConnected` for directed graphs.
- The original bundle had no holdout. See the [public follow-up](lx-41-go-public.md).
- The [populated cache comparison](#8-populated-cache-comparison) covers all eight missing answers.
- This bundle predates the [workspace script](lx-41-script-edges.md),
  [Helm](lx-41-helm-location.md) and [Python](lx-41-python-membership.md)
  readings. Each states its own limits.

## 7. Reproduction

Clone the pins above into a scratch directory outside the tree, kubernetes with the shard's
sparse patterns, then:

    FATHOM_LX41_GO=<go1.26.3 bin/go> FATHOM_LX41_SUBJECTS=<cobra>:<cli>:<prometheus> \
      FATHOM_LX41_MODULE_SUBJECTS=<kubernetes> go test -race ./pkg/depgraph/compose -run '^TestRollupNativeGoList$' -count=1 -v
    go test -race ./pkg/depgraph/compose -run '^TestRollupArithmetic$' -count=1
    fathom-lang rollup -root <subject> [-trust-unmeasured go] [-dependents UNIT]

## 8. Populated cache comparison

On the same public pins, Go 1.26.3 on darwin/arm64 listed the eight
previously unanswered directories. The product reader had no access to
the added dependencies. Only the offline Go listing used the populated
cache. The original empty-cache result stands.

| Subject | K1 empty cache | K1 populated cache | Rule 6 exclusions |
|---|---:|---:|---:|
| spf13/cobra | 0 | 1 | 1 |
| cli/cli | 254 | 254 | 7 |
| prometheus/prometheus | 93 | 100 | 15 |
| Total | 347 | 355 | 23 |

All 355 graded directories agreed with the listing. Rule 8 excluded
none. No eligible directory lacked an answer. The tools-only module
`internal/tools` in Prometheus had no packages to list. K2 remained
45/45, including Kubernetes. These numbers measure membership only.
They do not raise the dependency completeness share in section 4.

Use absolute paths for the same checkouts as in section 7. Export
`COBRA`, `PROM`, `FATHOM_LX41_GO`, `FATHOM_LX41_SUBJECTS` and
`FATHOM_LX41_MODULE_SUBJECTS`. Set `NW` to a new absolute directory
name in scratch space. The preparation step uses the public Go proxy
for six modules from Cobra and the Prometheus dependency shared by both
nested modules. It checks the module and go.mod hashes against the
pinned go.sum files and runs `go mod verify`. The comparison itself
uses `GOPROXY=off` and the unchanged grading test.

```sh
export NW
sh calibration/oracles/lang-library/lx41/warm_go.sh
export PINNED_GO="$FATHOM_LX41_GO"
export FATHOM_LX41_GO="$NW/go"
go test -race -count=1 -timeout 30m ./pkg/depgraph/compose -run '^TestRollupNativeGoList$' -v
```
