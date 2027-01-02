# LP2-122: Go files under `-any-build`

Read on 2026-12-24 with go1.27.4 on darwin/arm64.

## Projects

| Project | Commit |
|---|---|
| go-chi/chi | 9b9fb55def404397748a9fc7e044efe9db1d618e |
| prometheus/client_golang | 8179a560819f2c64ef6ade70e6ae4c73aecaca3c |
| spf13/cobra | 7da941c3547e93b8c9f70bbd3befca79c6335388 |
| gin-gonic/gin | 6ad6205e9c94a4b8a320219e28c37c29d22a7a2c |

## Agreement with `go list`

Check the four out into one folder and run
`FATHOM_ANY_BUILD_CORPUS=DIR go test ./pkg/lang/deps -run TestGoAnyBuild -v`.
Without the variable only the 32 seeded layouts run.

### Import comparison corrected on 2027-01-01

The December run used `go list -find`, which omits all three import
lists. That run checked file selection, siblings and local imports via
the parser. It did not establish package import agreement. On these
pins, linux/amd64 with cgo off returned 37 packages and zero import
entries with `-find`, versus 680 entries without it.

The rerun on go1.27.4 used `go list -e` with explicit JSON fields,
read-only modules and the network disabled. Over the ten settings in
`goAnySettings`, count one entry per package, setting, import path and
group (ordinary, internal test or external test). Exclude the cgo
pseudo-import C. Check the written imports on each file separately.

| Project | Listed Go files across settings | Complete | Import entries | Only named in unknowns |
|---|---:|---:|---:|---:|
| go-chi/chi | 56 | 56 | 660 | 0 |
| prometheus/client_golang | 126 | 68 | 3,777 | 630 |
| spf13/cobra | 36 | 18 | 582 | 40 |
| gin-gonic/gin | 89 | 89 | 1,760 | 0 |

All 6,779 entries had either an import edge (6,109) or an explicit
unknown (670). No listed file, written import or required sibling was
missing. No unmarked arc was absent from a setting, excluding targets
under `testdata` skipped by `./...`. No listed project package reported
an error. This compares direct imports and file sets. It does not require
transitive dependencies to be available offline.

The 32 seeded layouts read complete and supplied another 3,027 entries.
In 100 package and setting pairs Go reported a C file without cgo or
SWIG. These synthetic cases check the reported inputs only. Other package
errors fail the comparison. The all-file reading below includes files
outside these ten settings.

## Complete files

Every `.go` file of each project, with `-trust-unmeasured go`.

| Project | Files | Complete before | Complete with `-any-build` |
|---|---|---|---|
| go-chi/chi | 77 | 13 | 71 |
| prometheus/client_golang | 160 | 31 | 92 |
| spf13/cobra | 36 | 0 | 18 |
| gin-gonic/gin | 95 | 6 | 95 |

237 files stopped before only for an external test clause or for build constraints, platform names, cgo and the files
beside them. 226 of them read complete (0.95). No file was left out of the count.

The other stops are older rules: cobra declares `go 1.15`, and client_golang excludes a version of its own module.

## Main module exclusion replay on 2027-01-01

The same four pins and ten settings on go1.27.4 now yield 6,739 import
edges and 40 entries named only in unknowns. All 126 listed files in
`client_golang` read complete, up from 68. Its 630 previously unresolved
entries name packages supplied by the checkout even though it excludes
its published v1.12.1. The 40 remaining unknowns belong to cobra.
The other three projects' listed counts did not change. This replay
covers the listed files only. The December all-file counts above stand
as historical results.
