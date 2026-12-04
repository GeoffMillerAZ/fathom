LX-67 needs: B1 PASS 0 missing of 929 truth directories over 4 complete subjects; B2 PASS 0 unexplained, 25 extras listed; B3 PASS 0 differences on 954 directories, 0 label violations; B4 PASS 0 differences on 636 expressions; B5 PASS 0 differences; B6 PASS 0 failures on 752 files, 1,798 steps; B7 PASS byte-identical on 12,271 files and the goldens; B8 PASS; B9 PASS on rclone and cli (15 of 15 each) and tailscale (its one vet failure is upstream's own); fathom: vet and test pass on four platforms, no step fails on a missing file, windows/amd64 not measured (section 9)
Holdout owed: two public repositories named by the architect, not read here. Development pool only.

# LX-67 `needs` for Go: the build reading

Row LX-67 of [the library excellence plan](../../../plans/library-excellence.md), design note
[minimal vendoring needs for Go](../../../design/minimal-vendoring-needs-go.md) (use case U19). The count before
build is [lx-67-needs-count.md](lx-67-needs-count.md) (GO on four subjects). This reading grades the product view,
`fathom-lang needs` (`deps.Needs` in `pkg/lang/deps/needs.go`, read through the Go reader's unexported union read), on the same
pinned subjects (`calibration/oracles/lx-needs/pins.json`) with the bars fixed by the note before this reading.

## 1. Bars

| Bar | Minimum | Reading | Verdict |
|---|---|---|---|
| B1 sufficiency | 2 complete subjects, 200 truth directories | 4 complete subjects, 929 truth directories (fathom 30, tailscale 292, rclone 289, cli 318), 0 missing | PASS |
| B2 no unexplained extra | zero | 25 extras (tailscale), each listed with its reaches and why no five-platform default build selects the start; 0 unexplained | PASS |
| B3 files | 300 directories | 954 directories, 0 C3 differences, 0 label violations | PASS |
| B4 constraint rule | 500 expressions | 636 expressions (130 distinct constraints, seed 674), 592 vendored, 0 differences against `go mod vendor` | PASS |
| B5 embeds | every needed package with an embed line and no error | 0 differences per platform on 32 packages with embed files (fathom 0, tailscale 8, rclone 16, cli 8; the needed packages' `EmbedFiles`) | PASS |
| B6 reasons | 200 drawn files per subject (seed 67) | 752 files (fathom has 152 kept files, all drawn), 1,798 chain steps, 0 failures | PASS |
| B7 public reader unchanged | goldens and the development pool | `fathom-lang deps` over all 12,271 Go files of the five pinned trees: identical bytes before and after (sha256 per subject); the deps and fathom-lang goldens pass | PASS |
| B8 determinism | two runs, second path | byte-identical on two runs of every subject; the fixture is byte-identical from a second checkout path (`TestNeedsDeterministic`) | PASS |
| B9 the build proves it | each complete subject, five platforms | rclone 15 of 15, cli 15 of 15, tailscale 14 of 15 (the failing step is `go vet` on windows/amd64: nine `composites` findings the unmodified upstream tree reports identically), fathom: `go vet` and `go test -run '^$'` pass on darwin/arm64, darwin/amd64, linux/amd64 and linux/arm64; no failing step names a missing package or file (section 9) | PASS; fathom windows/amd64 not measured |

The negative control (prometheus, which has a `go.work`) reads not complete: 45 U2 stoppers, nothing kept.

## 2. Instrument

- The view: `deps.Needs(ctx, fsys, opt)` in `pkg/lang/deps/needs.go`. Its Go facts come from the Go reader's own
  read with a union flag and an unexported observer (`pkg/lang/deps/go_union.go`), which no caller can replace:
  the reader's `repositoryFS`, `readSource`, `config`, `resolveImport`, `withinPackage`, `packageEntries`,
  `nativeCompanion` and module rules, with the toolchain's "any tag" rule deciding package identity in union mode.
  The observer records the resolution at the reader's own `edge` and `unknown` sites. Every public caller leaves
  the flag false and the observer nil.
- The verb: `fathom-lang needs -root DIR -provider PATH [-consumer PATH ...] [-no-tests] [-on-unknown refuse|widen]
  [-max-files N] [-deadline DURATION] [-max-memory SIZE]`, read in the supervised child (memory ceiling 4 GiB,
  deadline 2 minutes by default). JSON `schema_version` 1, `fathom-lang schema needs`.
- The harness: `pkg/lang/deps/needs_subjects_test.go` (opt-in, `FATHOM_LX67_COUNT=1`, B9 with
  `FATHOM_LX67_BUILD=1`) and `pkg/lang/deps/needs_b4_test.go`. The toolchain runs only in the harness, offline
  (`GOPROXY=off`, `GOWORK=off`, `GOFLAGS=-mod=readonly`, `GOTOOLCHAIN=local`), with the version each pin names,
  over darwin/arm64, darwin/amd64, linux/amd64, linux/arm64 and windows/amd64.
- The prototype is gone: its two test files are deleted, its fixtures moved to `pkg/lang/deps/testdata/needs/`,
  and its count harness now grades the product view. No second implementation remains.

Command (scratch paths elided):

    GOMODCACHE=... GOCACHE=... FATHOM_LX67_COUNT=1 FATHOM_LX67_BUILD=1 FATHOM_LX67_SUBJECTS=... \
      FATHOM_LX67_GOROOTS=... go test -count=1 -run 'TestLX67(Bars|B4ConstraintRule)' ./pkg/lang/deps -v

## 3. Subjects, limits and stoppers

| Subject | Files walked | Seconds | Stoppers | Listed unresolved | Kept (unit member / embed) | Complete |
|---|---:|---:|---|---:|---|---|
| fathom | 10,481 | 1 | none | 0 | 152 / 0 | yes |
| tailscale | 3,095 | 1 | none | 0 | 1,321 / 23 | yes |
| rclone | 1,838 | 1 | none | 0 | 740 / 145 | yes |
| cli | 1,312 | 0 | none | 0 | 583 / 17 | yes |
| prometheus | 1,250 | 0 | U2 45 | 0 | 0 / 0 | no (control) |

Limits stated in every report: 200,000 files walked, 2 MiB per file and 4,096 entries per directory (the reader's),
the deadline and memory ceiling of the child. None was reached. The view's cause values are a new closed set, listed
in the schema: `U1-unparsable-followed-file`, `U2-unresolved-provider-import`, `U3-nested-module-in-provider`,
`U4-embed-unknown`, `U5-native-reach-outside-directory`, `U6-unread-file`, `U7-walk-limit`, `no-module-file`. The
reasons are another: `import`, `unit member`, `embed`, `compiled companion`, `tool line`, `linkname`,
`default.pgo`.

## 4. B1 and B2: directories

Truth is `go list -e -deps -test` of the consumer packages over the five platforms, test variants folded, restricted
to provider directories, plus in-module tool packages (none on any subject). Missing is 0 on every complete subject,
measured against the toolchain. The 25 tailscale extras are the count's 25 (24 start at
`cmd/tailscaled/with_cli.go:12`, custom tag `ts_include_cli`; `net/wsconn` starts at
`control/controlhttp/client_js.go:16`, js outside the five, and `derp/derphttp/websocket.go:14`, custom tag
`ts_debug_websockets`); the full list with every reach is the grade's `b2_extra_explained`. As the brief's correction
(a) says, the unexplained count is zero by construction for import edges; only a linkname edge can make it nonzero,
and `TestNeedsRuleFixtures` shows a linkname edge reaching a provider package from a root and from a provider file.

## 5. B3 and B5: files and embeds

B3 compares, per needed directory, the kept Go files labelled `selected` with `GoFiles`, `CgoFiles` and the
`IgnoredGoFiles` whose header does not name `ignore`, over the five platforms, and the kept compiled companions with
the compiled lists. The label check: a file labelled `no build selects` is in no platform's `GoFiles` or `CgoFiles`.

| Subject | Directories | Kept `selected` | Kept `no build selects` | C3 differences | Label violations | Companions kept / in `go list` |
|---|---:|---:|---:|---:|---:|---|
| fathom | 30 | 152 | 0 | 0 | 0 | 0 / 0 |
| tailscale | 317 | 1,318 | 3 | 0 | 0 | 0 / 0 |
| rclone | 289 | 734 | 6 | 0 | 0 | 0 / 0 |
| cli | 318 | 583 | 0 | 0 | 0 | 0 / 0 |

B5, graded per platform as the brief's correction (d) says: the embed targets of the files a platform builds equal
that platform's `EmbedFiles`, on every needed package with no `go list` error. Zero differences on every subject and
platform. cli's four `internal/licenses/embed/{linux-386,linux-arm,windows-386,windows-arm64}/PLACEHOLDER` are
reached only from `embed_{linux_386,linux_arm,windows_386,windows_arm64}.go`, which none of the five builds; they
are listed (`targets_reached_only_from_files_no_platform_builds`) and kept by the union definition. The harness
leaves out a package with any `go list` error, which is wider than the bar's "embed error": on tailscale that is 12
needed packages whose error is "build constraints exclude all Go files" on some platform; none of them holds a kept
embed target.

## 6. B4: the constraint rule

One generated dependency module behind a local `replace`, one file per expression with a unique import, then
`go mod vendor` offline with go1.27.4. 130 distinct random constraints over 15 tags (`ignore` three times in the
pool, so in every position: negated, inside `&&` and `||`, alone), each placed five ways: `//go:build` before the
package clause (130), its `+build` form before the clause with a blank line (118; 12 have no `+build` form), the
`+build` form in the doc comment with no blank line (118, never counts), `//go:build` in the doc comment (130,
evaluated) and `//go:build` after the clause (130, never counts); eight file-name suffixes and two ignored names
(`_` and `.`). 636 expressions, 0 differences. Correction (e) also asks for several `//go:build` lines where the
last one decides: the toolchain refuses such a package outright (`go mod vendor` exits with "multiple //go:build
comments"), so that case cannot be graded by vendoring; the view applies the brief's rule (the last line decides,
`TestGoUnionHeader`) and the difference from the toolchain is stated here.

## 7. B6: reasons

For each complete subject, 200 kept files drawn with seed 67 (fathom has 152, all drawn). Every step is checked at
its file and line: an import step's line imports the module path of the unit the next step (or the kept file)
lives in, a linkname step's line is a `//go:linkname` naming that package, a tool step is a `go.mod` line naming it,
an embed step is a `//go:embed` line and the last step; the first step starts at a consumer root. 1,798 steps, 0
failures.

## 8. Rules the subjects did not exercise

The subjects have no tool line into the module, no linkname line naming a provider package, no compiled companion in
a needed directory and no cgo preamble or native file reaching outside its directory. Those rules are proven on
fixtures written from scratch in `TestNeedsRuleFixtures`, at least three per rule: tool lines (a provider command
and its imports, `default.pgo` kept with a provider `main` package, a tool outside the module, a missing tool
package as U2), linkname (from a root, from a provider file, outside the module, a missing package as U2), compiled
companions (`.c`, `.h`, `.s`, `.syso` kept and a `.txt` not, a companion in a subdirectory, companions of a
directory nothing needs) and U5 (a quoted include outside the directory, `-I${SRCDIR}/..`, `-I ../inc` written as
two fields, a native `.c` include, and system headers, `-lm` and same-directory includes that are not stoppers). U1
on the header only, U4 and U6 on symlinks, U7 on a reached limit and `-on-unknown widen` have their own tests.

## 9. B9 on fathom

The first fathom B9 run built a scratch tree from the consumer as the count narrowed it (every directory outside
`third_party/`) and the kept set of `third_party/agentic-kit`; it failed on every platform because consumer packages
import `third_party/scip` and `third_party/app-kit`, which are neither consumer nor provider. That is a harness
defect, not a kept-set defect: the harness now keeps every file outside the provider and drops only the provider's
unkept files, which is what vendoring the provider leaves.

The rerun: `go vet` and `go test -run '^$' -exec true` of the 212 consumer packages pass on darwin/arm64,
darwin/amd64, linux/amd64 (cgo on) and linux/arm64. `go build` fails on every platform with one error only: three
consumer directories (`rules`, `schema/dependency-boundaries`, `schema/dependency-edges`) hold test files only, and
`go build` refuses such a package when the harness names it; the unmodified tree fails the same way. On
windows/amd64 every step fails in the consumer's own Unix-only files (`syscall.Flock`, `syscall.Kill`,
`syscall.Access`), which the unmodified tree also fails to compile: fathom does not build for Windows, so that
platform reads not measured for this subject. No failing step names a provider package or a missing file.
Cross-compiled platforms run with cgo off, because no C cross-compiler is installed here; the cgo files of the
provider are therefore built on linux/amd64 only.

## 10. Decisions applied and deviations

- D1 to D4 as ruled: consumer test files are roots, provider test files are never kept; `-on-unknown widen` ships;
  the truth uses the closure script's five platforms; a file no build selects is kept, labelled and not followed.
- Shape, as the maintainer ruled in round 2: no reader interface is exported. The need set lives in `pkg/lang/deps`
  as one function, `deps.Needs(ctx, fsys, NeedsOptions) (NeedsReport, error)`, with its result types; it reads
  through the union read directly, so no caller can pass a reader. The observer and the union flag stay unexported
  and are off for every public caller. Proposed text for the decision record: "The needs view is `deps.Needs`, not
  a `pkg/lang/view` function: it needs the Go reader's own read, and HLP-1 keeps `pkg/lang/view` free of
  `pkg/lang/deps`."
- The capability matrix gains `needs` (needs `read` and `deps`) with a fallback cap `unmeasured` whose closing row
  is LX-69 (open), and a Go entry backed by this reading. The Go cell is derived from the Go facts as for every
  other view, so it reads what the Go `deps` fact reads; no dialect without evidence reads proven.
- Not done: a holdout (owed), `vendor/` and workspace providers (R1, LX-67b), references that are not Go imports
  (LX-69), the check (LX-68), and narrowing B5's exclusion from any `go list` error to an embed error.
