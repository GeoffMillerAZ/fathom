LX-67e verdict: ESTABLISHED

# LX-67e B9 on the F82 holdout subjects

B9 asks whether the set `fathom-lang needs` keeps is sufficient. For each subject, a scratch tree held only the
consumer (every package outside the provider), `go.mod`, `go.sum` and the files the view kept. In that tree the
consumer's packages ran `go build`, `go vet` and `go test -run '^$'` on darwin/arm64, darwin/amd64, linux/amd64,
linux/arm64 and windows/amd64. The same fifteen steps also ran on the unmodified subject at its pin as the control.
The subjects and pins are the ones in the [F82 holdout pins](../../../../calibration/oracles/lx-needs/holdout-pins-f82.json).
The provider is `pkg` for both, by the pinned rule, and the view ran with no `-consumer` flag and the reader on main.

| Subject | Toolchain | Measured (control passes) | Kept-set failures | Subject verdict |
|---|---|---|---|---|
| helm v4.3.2 | go1.26.0 (the `go` line of its `go.mod`) | 13 of 15 | 0 | ESTABLISHED |
| kind v0.33.0 | go1.18 (the oldest that compiles its dependency graph) | 15 of 15 | 0 | ESTABLISHED |
| kind v0.33.0 | go1.17 (the `go` line of its `go.mod`) | 0 of 15 | 0 | NOT ESTABLISHED: nothing measurable |

Pair verdict: ESTABLISHED. The weaker subject decides, and both subjects are ESTABLISHED on the toolchain the
dependency graph allows. kind's pinned go1.17 cannot compile its downloaded dependency `github.com/BurntSushi/toml`
v1.4.0, which uses `any`, so the control fails all fifteen steps. Bar 5 of issue 444 covers that case: the subject
was also run with the oldest toolchain that compiles the graph. go1.18 is that toolchain, since no go1.17 patch
release has `any`. The go1.17 row is reported apart. Not one step passed on the control and failed on the kept set,
so no file or package is missing.

## Environment

- Linux amd64 session, toolchains installed in a scratch directory outside the repository, `GOTOOLCHAIN=local`.
  `go version` reported go1.26.0, go1.18 and go1.17 for the three runs.
- `CGO_ENABLED=0` on every platform for both trees, because every subject package builds without cgo.
- Workspace mode off (`GOWORK=off`), with no `go.work` at either root. `GOFLAGS=-mod=readonly`.
- Modules were downloaded once per subject and toolchain (`go mod download all`) into a module cache for that pair.
  Every step then ran with `GOPROXY=off`. The download added `go.sum` lines, so both subject `go.sum` files were
  restored to the pin before any step, and the clones were clean at the pin when measured.
- `go test` ran with `-exec true`, so test binaries compile for each platform and are not run.
- Harness: `TestLX67eHoldoutBuild` in `pkg/lang/deps/needs_holdout_build_test.go`, opt-in with `FATHOM_LX67E=1`.
  It shares the scratch-tree builder with the LX-67 subject harness. Neither subject's sources were read beyond
  what the toolchain printed.

## Harness correction during the run

The first kind run with go1.18 failed all fifteen steps on the kept set with `error obtaining VCS status`. kind's
consumer includes the module root package. The scratch-tree builder treated the root's dot-directories as inert
and copied the subject's `.git` metadata into the scratch tree, which broke VCS stamping. That is a defect in the
test harness, not in the view. The builder now skips version-control metadata (`TestLX67KeptTreeSkipsVCS`). After
the fix, all fifteen steps passed. The table reports runs made only with the corrected harness.

## Steps

| Subject | Toolchain | Platform | Step | cgo | Unmodified | Kept set | Result |
|---|---|---|---|---|---|---|---|
| helm v4.3.2 | go1.26.0 | darwin/arm64 | go build | off | pass | pass | pass |
| helm v4.3.2 | go1.26.0 | darwin/arm64 | go vet | off | pass | pass | pass |
| helm v4.3.2 | go1.26.0 | darwin/arm64 | go test -run '^$' | off | pass | pass | pass |
| helm v4.3.2 | go1.26.0 | darwin/amd64 | go build | off | pass | pass | pass |
| helm v4.3.2 | go1.26.0 | darwin/amd64 | go vet | off | pass | pass | pass |
| helm v4.3.2 | go1.26.0 | darwin/amd64 | go test -run '^$' | off | pass | pass | pass |
| helm v4.3.2 | go1.26.0 | linux/amd64 | go build | off | pass | pass | pass |
| helm v4.3.2 | go1.26.0 | linux/amd64 | go vet | off | pass | pass | pass |
| helm v4.3.2 | go1.26.0 | linux/amd64 | go test -run '^$' | off | pass | pass | pass |
| helm v4.3.2 | go1.26.0 | linux/arm64 | go build | off | pass | pass | pass |
| helm v4.3.2 | go1.26.0 | linux/arm64 | go vet | off | pass | pass | pass |
| helm v4.3.2 | go1.26.0 | linux/arm64 | go test -run '^$' | off | pass | pass | pass |
| helm v4.3.2 | go1.26.0 | windows/amd64 | go build | off | pass | pass | pass |
| helm v4.3.2 | go1.26.0 | windows/amd64 | go vet | off | fail | fail | not measured: same failure on both, an upstream test file of `internal/plugin/installer` uses `syscall.Umask`, undefined on windows |
| helm v4.3.2 | go1.26.0 | windows/amd64 | go test -run '^$' | off | fail | fail | not measured: same failure on both, `syscall.Umask` undefined on windows in the same test file |
| kind v0.33.0 | go1.18 | darwin/arm64 | go build | off | pass | pass | pass |
| kind v0.33.0 | go1.18 | darwin/arm64 | go vet | off | pass | pass | pass |
| kind v0.33.0 | go1.18 | darwin/arm64 | go test -run '^$' | off | pass | pass | pass |
| kind v0.33.0 | go1.18 | darwin/amd64 | go build | off | pass | pass | pass |
| kind v0.33.0 | go1.18 | darwin/amd64 | go vet | off | pass | pass | pass |
| kind v0.33.0 | go1.18 | darwin/amd64 | go test -run '^$' | off | pass | pass | pass |
| kind v0.33.0 | go1.18 | linux/amd64 | go build | off | pass | pass | pass |
| kind v0.33.0 | go1.18 | linux/amd64 | go vet | off | pass | pass | pass |
| kind v0.33.0 | go1.18 | linux/amd64 | go test -run '^$' | off | pass | pass | pass |
| kind v0.33.0 | go1.18 | linux/arm64 | go build | off | pass | pass | pass |
| kind v0.33.0 | go1.18 | linux/arm64 | go vet | off | pass | pass | pass |
| kind v0.33.0 | go1.18 | linux/arm64 | go test -run '^$' | off | pass | pass | pass |
| kind v0.33.0 | go1.18 | windows/amd64 | go build | off | pass | pass | pass |
| kind v0.33.0 | go1.18 | windows/amd64 | go vet | off | pass | pass | pass |
| kind v0.33.0 | go1.18 | windows/amd64 | go test -run '^$' | off | pass | pass | pass |
| kind v0.33.0 | go1.17 | darwin/arm64 | go build | off | fail | fail | not measured: same failure on both, dependency `github.com/BurntSushi/toml` v1.4.0 uses `any` ("module requires Go 1.18") |
| kind v0.33.0 | go1.17 | darwin/arm64 | go vet | off | fail | fail | not measured: same failure on both, dependency `github.com/BurntSushi/toml` v1.4.0 uses `any` ("module requires Go 1.18") |
| kind v0.33.0 | go1.17 | darwin/arm64 | go test -run '^$' | off | fail | fail | not measured: same failure on both, dependency `github.com/BurntSushi/toml` v1.4.0 uses `any` ("module requires Go 1.18") |
| kind v0.33.0 | go1.17 | darwin/amd64 | go build | off | fail | fail | not measured: same failure on both, dependency `github.com/BurntSushi/toml` v1.4.0 uses `any` ("module requires Go 1.18") |
| kind v0.33.0 | go1.17 | darwin/amd64 | go vet | off | fail | fail | not measured: same failure on both, dependency `github.com/BurntSushi/toml` v1.4.0 uses `any` ("module requires Go 1.18") |
| kind v0.33.0 | go1.17 | darwin/amd64 | go test -run '^$' | off | fail | fail | not measured: same failure on both, dependency `github.com/BurntSushi/toml` v1.4.0 uses `any` ("module requires Go 1.18") |
| kind v0.33.0 | go1.17 | linux/amd64 | go build | off | fail | fail | not measured: same failure on both, dependency `github.com/BurntSushi/toml` v1.4.0 uses `any` ("module requires Go 1.18") |
| kind v0.33.0 | go1.17 | linux/amd64 | go vet | off | fail | fail | not measured: same failure on both, dependency `github.com/BurntSushi/toml` v1.4.0 uses `any` ("module requires Go 1.18") |
| kind v0.33.0 | go1.17 | linux/amd64 | go test -run '^$' | off | fail | fail | not measured: same failure on both, dependency `github.com/BurntSushi/toml` v1.4.0 uses `any` ("module requires Go 1.18") |
| kind v0.33.0 | go1.17 | linux/arm64 | go build | off | fail | fail | not measured: same failure on both, dependency `github.com/BurntSushi/toml` v1.4.0 uses `any` ("module requires Go 1.18") |
| kind v0.33.0 | go1.17 | linux/arm64 | go vet | off | fail | fail | not measured: same failure on both, dependency `github.com/BurntSushi/toml` v1.4.0 uses `any` ("module requires Go 1.18") |
| kind v0.33.0 | go1.17 | linux/arm64 | go test -run '^$' | off | fail | fail | not measured: same failure on both, dependency `github.com/BurntSushi/toml` v1.4.0 uses `any` ("module requires Go 1.18") |
| kind v0.33.0 | go1.17 | windows/amd64 | go build | off | fail | fail | not measured: same failure on both, dependency `github.com/BurntSushi/toml` v1.4.0 uses `any` ("module requires Go 1.18") |
| kind v0.33.0 | go1.17 | windows/amd64 | go vet | off | fail | fail | not measured: same failure on both, dependency `github.com/BurntSushi/toml` v1.4.0 uses `any` ("module requires Go 1.18") |
| kind v0.33.0 | go1.17 | windows/amd64 | go test -run '^$' | off | fail | fail | not measured: same failure on both, dependency `github.com/BurntSushi/toml` v1.4.0 uses `any` ("module requires Go 1.18") |

## Not done

- No run with cgo on. The control and kept set both build every platform without cgo, and bar 5 asks for
  cgo off where the packages allow it.
- No toolchain between go1.18 and go1.26.0 ran on kind, and no toolchain other than go1.26.0 ran on helm.
- No darwin or windows host ran the steps. The darwin and windows results are cross-compiles from Linux.
