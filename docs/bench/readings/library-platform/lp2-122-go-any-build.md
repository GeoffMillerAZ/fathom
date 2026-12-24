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

Over ten GOOS, GOARCH and cgo settings no file or import that `go list` reports was missing, and no unmarked arc was
absent from a setting. An import that an unknown names counts as disclosed, not missing. Arcs into `testdata` folders
are not judged, because `go list ./...` skips them. All 32 seeded layouts read complete.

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
