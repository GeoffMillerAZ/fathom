LX-67 count: GO
fathom truth 30, needed 30, missing 0, extra unexplained 0, complete; tailscale truth 292, needed 317, missing 0, extra unexplained 0, complete; rclone truth 289, needed 289, missing 0, extra unexplained 0, complete; cli truth 318, needed 318, missing 0, extra unexplained 0, complete; prometheus (negative control) truth 98, needed 0, missing 98, extra unexplained 0, not complete

# LX-67 `needs` for Go: the count before build

Row LX-67 of [the library excellence plan](../../../plans/library-excellence.md), design note
[minimal vendoring needs for Go](../../../design/minimal-vendoring-needs-go.md) (use case U19). This lane is the
count only: a prototype of the definition in an opt-in test, the subjects pinned, and this reading. No view, no
verb, no product code. Every subject is a development subject. No holdout was run; one is owed after the row (two
public repositories named by the architect).

## 1. Instrument

- Prototype: `pkg/lang/deps/lx67_needs_proto_test.go` (package `deps`, test code only). It reuses the Go reader's
  own `repositoryFS`, `readSource`, `goRead.config`, `importSuffix`, `withinPackage`, `packageEntries`,
  `nativeCompanion` and the module rules of `resolveImport`, and adds the union constraint rule (cmd/go's
  `eval` with the `*` tag set). No non-test file changed. Every prototype method carries an `lx67` prefix: an
  unprefixed `config` method in the same package made the index lose the `readGo -> config` edge and failed row
  GOD-1 at the first pre-push verify; the rename restored it (verify 2,518 of 2,519 claimed, the remaining one
  RT-161, platform-excluded on Linux and unchanged from main).
- Fixture: `pkg/lang/deps/testdata/lx67-needs` (module `example.com/needs`), read complete by
  `TestLX67NeedsFixtureReadsComplete` before any subject was read: a platform-only directory, a contradictory-tag
  file (`linux && !linux`, admitted), a linkname edge, a glob embed keeping an `_` name, an `ignore` file kept and
  labelled `no build selects` and not followed, a C companion, a consumer-test-only import, and a provider test
  import that is never kept. `TestLX67AnyTagRule` holds the rule on 12 expressions.
- Count: `pkg/lang/deps/lx67_needs_count_test.go`, opt-in (`FATHOM_LX67_COUNT=1`). `TestLX67Stoppers` lists the
  stoppers by cause; `TestLX67Count` grades against `go list`.
- Pins: `calibration/oracles/lx-needs/pins.json`, committed and pushed before the first run. Toolchains are the
  version each module file names (go1.27.3, go1.27.4, go1.26.0, go1.27.4, go1.26.7), installed into a scratch
  directory and run with `GOTOOLCHAIN=local`. Modules were fetched once online; every graded `go list` ran with
  `GOPROXY=off`, `GOWORK=off`, `GOFLAGS=-mod=readonly`, `CGO_ENABLED=1`, over darwin/arm64, darwin/amd64,
  linux/amd64, linux/arm64 and windows/amd64 (D3).
- Limits per subject, recorded in each run: 400,000 files walked, 2 MiB per file (the reader's), 4,096 entries per
  directory (the reader's), a 15 minute deadline. None was reached. Files walked: fathom 10,481, tailscale 3,095,
  rclone 1,838, cli 1,312, prometheus 1,250. The prototype read each subject in under 2 seconds.

Command (scratch paths elided):

    GOMODCACHE=... GOCACHE=... FATHOM_LX67_COUNT=1 FATHOM_LX67_SUBJECTS=... FATHOM_LX67_GOROOTS=... \
      go test -count=1 -run 'TestLX67(Stoppers|Count)' ./pkg/lang/deps -v

## 2. Subjects (C1)

Each named repository was checked at its newest release tag: one root `go.mod`, no `go.work` (prometheus has one,
as the control needs), a `main` consumer. None needed the hugo substitute.

| Subject | Tag | Commit | Consumer | Provider |
|---|---|---|---|---|
| fathom | (none) | `9b44007aa951824b5d1629880dd7394c8dae05b7` | every package outside `third_party/` (212 packages, the roots of source (a) of `scripts/kit-closure.sh`) | `third_party/agentic-kit` |
| tailscale | v1.106.3 | `7e9999a533f50c39f18919e1879bc48cd963036c` | `cmd/tailscaled` | the rest of the module |
| rclone | v1.76.0 | `e982ff36668f5130d94b4f70409babb3d964df42` | the root package | the rest of the module |
| cli | v2.106.1 | `9171e63e7e6028db976bd064d9f65ce62c93d2ff` | `cmd/gh` | the rest of the module |
| prometheus | v3.16.0 | `e2e28adeee2c5883d000fc82aca6008cfbf7e96d` | `cmd/prometheus` | the rest of the module (negative control) |

The fathom consumer is E1 narrowed with `-consumer` to the directories outside `third_party/`, so its roots equal
source (a)'s roots; E1 unnarrowed would also make the app-kit mirror a consumer.

## 3. Stoppers by cause (taken first)

| Subject | U1 | U2 | U3 | U4 | U5 | U6 | U7 | Complete |
|---|---:|---:|---:|---:|---:|---:|---:|---|
| fathom | 0 | 0 | 0 | 0 | 0 | 0 | 0 | yes |
| tailscale | 0 | 0 | 0 | 0 | 0 | 0 | 0 | yes |
| rclone | 0 | 0 | 0 | 0 | 0 | 0 | 0 | yes |
| cli | 0 | 0 | 0 | 0 | 0 | 0 | 0 | yes |
| prometheus | 0 | 45 | 0 | 0 | 0 | 0 | 0 | no |

No cause fires on every subject, so this is not a definition defect. The zeros are measured, not by construction:
each cause could fire on these trees. U3: fathom's provider holds 2 nested modules and cli's 1; none is imported.
U4: the subjects evaluate 59, 19, 17 and 17 embed patterns. U5: fathom has 11 cgo `#include <...>` lines and
tailscale one `#cgo` flag line, none reaching outside its directory. Prometheus's 45 are every module-internal
import of its consumer's root files: the `go.work` file makes the module ambiguous (R1), so nothing is followed.
Its needed count of 0 holds by construction under `-on-unknown refuse`.

## 4. Directories (C2)

Truth is `go list -e -deps -test` of the consumer packages over the five platforms, test variants folded,
restricted to provider directories, plus in-module tool packages (none on any subject). `go list` reported no
package error on any subject.

| Subject | Truth | Needed | Missing | Extra | Extra explained | Extra unexplained | Complete |
|---|---:|---:|---:|---:|---:|---:|---|
| fathom | 30 | 30 | 0 | 0 | 0 | 0 | yes |
| tailscale | 292 | 317 | 0 | 25 | 25 | 0 | yes |
| rclone | 289 | 289 | 0 | 0 | 0 | 0 | yes |
| cli | 318 | 318 | 0 | 0 | 0 | 0 | yes |
| prometheus | 98 | 0 | 98 | 0 | 0 | 0 | no |

An extra is explained when every reach into it starts at a file that none of the five platforms builds (not in
any platform's `GoFiles`, `CgoFiles`, `TestGoFiles` or `XTestGoFiles`). Tailscale's 25 are all explained, for
example `cmd/tailscale/cli`, reached only from `cmd/tailscaled/with_cli.go` (`//go:build ts_include_cli`): the
union reading keeps what a non-default tag selects (R2). Missing 0 is measured against an independent oracle and
could have been anything; extra unexplained 0 likewise.

## 5. Files (C3)

Per needed directory, the Go files and compiled companions E3 keeps against the union over the five platforms of
`go list` `GoFiles`, `CgoFiles`, `IgnoredGoFiles` (test files dropped) and the compiled lists.

| Subject | Directories compared | Directories with a difference | Go files only kept | Go files only in `go list` | Kept `no build selects` | Companions kept / in `go list` | Embed files kept / in `go list` |
|---|---:|---:|---:|---:|---:|---|---|
| fathom | 30 | 0 | 0 | 0 | 0 | 0 / 0 | 0 / 0 |
| tailscale | 317 | 0 | 0 | 0 | 3 | 0 / 0 | 23 / 23 |
| rclone | 289 | 0 | 0 | 0 | 6 | 0 / 0 | 145 / 145 |
| cli | 318 | 0 | 0 | 0 | 0 | 0 / 0 | 17 / 13 |

954 directories compared, zero Go-file differences. The companion zeros are agreement on directories that hold no
companion file: the subjects do not exercise E3's companion rule. The 4 cli embed files kept and absent from
`go list` are `internal/licenses/embed/{linux-386,linux-arm,windows-386,windows-arm64}/PLACEHOLDER`, targets of
`embed_linux_386.go` and its siblings, files no one of the five platforms builds. The union keeps them by
definition. Embeds are reported here, not gated; see the note on B5 below.

## 6. Sizes (C4)

| Subject | Embed patterns by form | cgo preamble lines by form | Nested modules in provider | Tool lines (in module) | Linkname lines naming a provider package |
|---|---|---|---:|---|---:|
| fathom | literal file 36, directory 16, glob 7 | `#include <...>` 11 | 2 | 0 (0) | 0 |
| tailscale | literal file 15, glob 3, directory 1 | `#include <...>` 2, `#cgo` 1 | 0 | 2 (0) | 0 |
| rclone | literal file 14, glob 2, directory 1 | none | 0 | 0 (0) | 0 |
| cli | `all:` directory 9, literal file 8 | none | 1 | 0 (0) | 0 |
| prometheus | none (nothing followed) | none | 4 | 0 (0) | 0 |

Patterns count every evaluated pattern, consumer roots included. The tool-line and linkname paths of the
definition are not exercised by these subjects.

## 7. Gate

Fixed by the note before the reading: GO if at least two subjects read complete with zero missing directories, no
subject misses a directory where it reads complete, and the negative control reads not complete. Four subjects
read complete with zero missing; the control reads not complete. **GO.**

For the build lane's bars, from this count (development pool, no holdout): B1 pooled truth 929 directories over 4
complete subjects (minimum 200 and 2; fathom's 30 is at the 30 floor and counts), zero missing. B2 zero
unexplained. B3 954 directories (minimum 300), zero Go-file differences.

## 8. What this count does not show

- B4 (constraint rule against `go mod vendor`, 500 expressions), B5, B6 (reasons), B7 (public reader unchanged),
  B8 (determinism) and B9 (scratch build) are build-lane bars and were not run.
- B5 as written compares the union's embed expansion with `go list` over the five platforms. A pattern in a file
  no one of the five builds (cli's four) is a difference by definition, not an error; the build lane needs B5 read
  over the files the five platforms build, or the difference explained the way B2 explains an extra.
- Companion, tool-line and linkname rules are untested by these subjects (zero occurrences in needed directories).
- The prototype parses `+build` headers approximately (the doc comment group is excluded, no blank-line rule);
  B4 is where the rule is graded.
- Trusted unmeasured: the Go reader is an unmeasured dialect; this reading measures the prototype, not the view.
