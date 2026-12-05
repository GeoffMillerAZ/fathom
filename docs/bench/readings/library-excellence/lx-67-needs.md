LX-67 needs, round 4 (the narrowed set): two subjects still read complete, fathom and cli; tailscale (provider util) and rclone (provider backend) read not complete (each a U2 on `syscall/js`, which the reader's standard library inventory does not hold, and rclone also a U7 on a consumer test file over 2 MiB). Complete covers the tree: a module outside the tree that imports a package of this module back is not read (outside_modules lists each one reached), and a go.work above the root or named by GOWORK is not seen. B1 MET at its minimum: 0 missing of 301 truth directories over 2 complete subjects (fathom 30, cli 271); B2 PASS 0 extras, 0 unexplained; B3 PASS 0 differences on 301 directories; B5 PASS 0 differences on 3 packages with embed files (1,355 platform-package pairs); B6 PASS 0 failures on 352 files, 761 steps; B8 PASS; B9 PASS cli 15 of 15, fathom 12 of 15: build, vet and test pass on darwin/arm64, darwin/amd64, linux/amd64 and linux/arm64 from a tree of only the reported consumer and passed-through directories, the module files and the kept set (windows/amd64 not measured: unmodified fathom does not compile for Windows), and on every subject four of the five platforms built with cgo off (cgo on linux/amd64 only); B10 PASS 0 false completes on 300 generated trees, 122 complete (14 false completes, all workspace seeds, on the round 3 product); B4 and B7 not rerun (no round 4 change reaches them). Round 3 line 1, superseded: LX-67 needs: fathom B9 build, vet and test pass on darwin/arm64, darwin/amd64, linux/amd64 and linux/arm64 from a tree of only the reported consumer and passed-through directories, the module files and the kept set (windows/amd64 not measured: unmodified fathom does not compile for Windows); on every subject four of the five platforms built with cgo off (cgo on linux/amd64 only); the tailscale windows/amd64 vet comparison with unmodified upstream was a manual run (same 9 findings at the same positions). B1 PASS 0 missing of 929 truth directories over 4 complete subjects; B2 PASS 0 unexplained, 25 extras listed; B3 PASS 0 differences on 954 directories, 0 label violations, ignore split by go list alone; B4 PASS 0 differences on 636 expressions; B5 PASS 0 differences; B6 PASS 0 failures on 752 files, 1,798 steps; B7 PASS byte-identical on 12,271 files and the goldens; B8 PASS; B9 PASS rclone and cli 15 of 15, tailscale 14 of 15 (upstream's own vet findings), fathom 12 of 15 (windows/amd64 not measured); B10 PASS 0 false completes on 300 generated trees, 135 read complete (17 false completes before round 3)
Development pool only. The [independent F82 holdout](lx-67-f82-holdout.md) passed directory completeness. Holdout B9 remains unestablished.

# LX-67 `needs` for Go: the build reading

Row LX-67 of [the library excellence plan](../../../plans/library-excellence.md), design note
[minimal vendoring needs for Go](../../../design/minimal-vendoring-needs-go.md) (use case U19). The count before
build is [lx-67-needs-count.md](lx-67-needs-count.md) (GO on four subjects). This reading grades the product view,
`fathom-lang needs` (`deps.Needs` in `pkg/lang/deps/needs.go`, read through the Go reader's unexported union read), on the same
pinned subjects (`calibration/oracles/lx-needs/pins.json`) with the bars fixed by the note before this reading.

## 0. Round 4: the narrowed set

Round 4 of issue 430 narrows the set the view reads complete, after a fourth review found a false complete through
a `go.work` file. The view reads complete only for a consumer with no `-consumer` flag, no native file in a needed
directory, no `replace` line in the module file and no `go.work` file or `vendor/` directory at the root; anything
else reads not complete with one `outside-complete-set` stopper per reason, its detail naming the reason (a new value
of the view's closed cause set, listed in the schema). The standard library is decided by the reader's own inventory
(`goruntime.ContainsTarget`), and any other path with no dot in its first element is a U2 stopper. The report gains
`outside_modules`: each module outside the tree a target ended in, with the first file and line that reached it.
Complete covers the tree: none of those modules is read, so one that imports a package of this module back (a plugin
that requires this module) is not seen, and a `go.work` file above the root or named by `GOWORK`, which the
toolchain would use, is not seen either.

Subjects re-posed by the rule fixed in the brief and recorded in `calibration/oracles/lx-needs/pins.json` (`round4`)
and pushed before any run: for each public subject at its existing pin, the provider is the top-level directory that
holds the most Go package directories, with no `-consumer` flag; the truth is `go list -e -deps -test` of every
package outside the provider over the five platforms. This repository keeps `third_party/agentic-kit` and is read
the same way (its earlier reading passed one `-consumer` pattern per top-level directory outside `third_party`).

| Subject | Provider (package dirs) | Complete | Stoppers | Truth dirs | Needed | Missing | Extra | B3 dirs | B5 packages | B6 files / steps | B9 |
|---|---|---|---|---:|---:|---:|---:|---:|---:|---|---|
| fathom | `third_party/agentic-kit` | yes | none | 30 | 30 | 0 | 0 | 30 | 0 | 152 / 187 | 12 of 15 (windows/amd64 not measured) |
| cli | `pkg` (275) | yes | none | 271 | 271 | 0 | 0 | 271 | 3 | 200 / 574 | 15 of 15 |
| tailscale | `util` (83) | no | U2 `syscall/js` at `cmd/tsconnect/wasm/wasm_js.go:24` | 71 | 71 | 0 | 0 | not graded | not graded | not graded | not run |
| rclone | `backend` (119) | no | U2 `syscall/js` at `fs/rc/js/main.go:17`; U7 `max_file_bytes` on `lib/encoder/encoder_cases_test.go` (2.4 MB, a consumer test file) | 118 | 118 | 0 | 0 | not graded | not graded | not graded | not run |
| prometheus (control) | rest of the module, `-consumer cmd/prometheus` | no | U2 89, `outside-complete-set` 2 (the `-consumer` flag, the `go.work`) | 98 | 0 | 98 | 0 | | | | |

| Bar | Minimum | Round 4 reading | Verdict |
|---|---|---|---|
| B1 sufficiency | 2 complete subjects, 200 truth directories, a subject under 30 does not count | 2 complete subjects (fathom 30, cli 271), 301 truth directories, 0 missing | MET, at its minimum of subjects |
| B2 no unexplained extra | zero | 0 extras on both complete subjects | PASS |
| B3 files | 300 directories | 301 directories, 0 C3 differences, 0 label violations | PASS |
| B5 embeds | every needed package with an embed line and no error | 3 packages with embed files (cli), 0 differences over 1,355 platform-package pairs | PASS |
| B6 reasons | 200 drawn files per subject (seed 67) | 352 files (fathom has 152 kept, all drawn), 761 steps, 0 failures | PASS |
| B8 determinism | two runs | byte-identical on two runs of every subject | PASS |
| B9 the build proves it | each complete subject, five platforms | cli 15 of 15; fathom 12 of 15, the three windows/amd64 steps fail on `syscall.Flock`, `syscall.O_NOFOLLOW` and the like in fathom's own packages, which unmodified fathom does not compile for either; no failing step names a missing package or file; cgo on linux/amd64 only | PASS; fathom windows/amd64 not measured |
| B10 generated differential | 300 seeds, at least 100 complete | 300 seeds, 122 complete, 0 false completes | PASS |
| B4, B7 | | not rerun: round 4 touches neither the constraint rule nor the public reader (`go.go` is unchanged; the union read gained only the module's require and replace lines) | round 3 readings stand |

Tailscale and rclone each stop on `syscall/js`, a standard library package of the js/wasm port that the reader's
pinned inventory (Go 1.27.4's non-cgo ports) does not hold. Item 2 of the round asked for that inventory, so the
view says unknown there; the reading is not complete, not wrong. Widening the inventory, or the complete set, is a
later row. Neither subject misses a truth directory (0 of 71 and 0 of 118), but a subject that reads not complete
does not count.

B10, round 4 (`pkg/lang/deps/needs_b10_test.go`). The seeds are posed by family, `seed % 20`: 0 to 2 are workspace
seeds (a `go.work` at the root with `use (. ./lib/foo)` or with `use .` and `replace foo => ./lib/foo`, a module
`foo`, or one time in four `example.net/foo`, at `lib/foo`, its package `lib/foo/x` imported from `cmd/app` or `mid`
four times in five, and in three of five seeds no other in-module import, the review's shape), read by the toolchain
with the workspace on (`GOWORK` set, no `-mod` flag); 3 to 14 are drawn inside the narrowed set (no `replace` line,
no `-consumer` flag, no required nested module, no tool line outside the module path); 15 to 19 are drawn as in
round 3 (the same trees). Seeds 1 to 300.

| | Round 3 product | Round 4 product |
|---|---|---|
| read complete (general / narrowed / workspace) | 163 (32 / 114 / 17) | 122 (8 / 114 / 0) |
| complete without a toolchain directory | 14, every one a workspace seed missing `lib/foo/x` (seeds 20, 41, 60, 80, 82, 101, 140, 141, 142, 160, 162, 182, 280, 282) | 0 |
| not complete, seeds by cause (a seed may count under several) | U2 56, U3 37, U4 36, U7 31 | U2 73, U3 37, U4 36, U7 31, `outside-complete-set` 110 |
| widen keeps every toolchain directory without proof, or says the listing is partial (reported, not gated) | 135 of 137 | 178 of 178 |

It runs in 32 seconds on four cores (the workspace seeds add toolchain runs), over the 30 seconds that keep it in
the ordinary test run, so it now runs only with `FATHOM_LX67_B10=1` (and a `go` toolchain on the path).

## 1. Bars (round 3 poses, superseded by section 0)

| Bar | Minimum | Reading | Verdict |
|---|---|---|---|
| B1 sufficiency | 2 complete subjects, 200 truth directories | 4 complete subjects, 929 truth directories (fathom 30, tailscale 292, rclone 289, cli 318), 0 missing | PASS |
| B2 no unexplained extra | zero | 25 extras (tailscale), each listed with its reaches and why no five-platform default build selects the start; 0 unexplained | PASS |
| B3 files | 300 directories | 954 directories, 0 C3 differences, 0 label violations; whether a file names `ignore` is decided from `go list` alone (section 5) | PASS |
| B4 constraint rule | 500 expressions | 636 expressions (130 distinct constraints, seed 674), 592 vendored, 0 differences against `go mod vendor` | PASS |
| B5 embeds | every needed package with an embed line and no error | 0 differences per platform on 32 packages with embed files (fathom 0, tailscale 8, rclone 16, cli 8; the needed packages' `EmbedFiles`) | PASS |
| B6 reasons | 200 drawn files per subject (seed 67) | 752 files (fathom has 152 kept files, all drawn), 1,798 chain steps, 0 failures | PASS |
| B7 public reader unchanged | goldens and the development pool | `fathom-lang deps` over all 12,271 Go files of the five pinned trees, built from `origin/main` (before) and from this branch after round 2 (after): identical bytes (sha256 per subject); the deps and fathom-lang goldens pass | PASS |
| B8 determinism | two runs, second path | byte-identical on two runs of every subject; the fixture is byte-identical from a second checkout path (`TestNeedsDeterministic`) | PASS |
| B9 the build proves it | each complete subject, five platforms | rclone 15 of 15, cli 15 of 15, tailscale 14 of 15 (the failing step is `go vet` on windows/amd64: nine `composites` findings that a manual run of the same vet on the unmodified upstream tree reports at the same nine positions), fathom 12 of 15: `go build`, `go vet` and `go test -run '^$'` pass on darwin/arm64, darwin/amd64, linux/amd64 and linux/arm64; cgo on linux/amd64 only for every subject; no failing step names a missing package or file (section 9) | PASS; fathom windows/amd64 not measured |
| B10 generated differential | 300 seeds, at least 100 complete | 300 seeds, 135 complete, 0 complete without a provider directory `go list -deps -test` lists on three configurations; 165 not complete, counted by cause (section 11) | PASS |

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
  deadline 2 minutes by default). JSON `schema_version` 1, `fathom-lang schema needs`. `limits` states
  `max_files`, the reader's fixed `max_file_bytes` and `max_directory_entries`, and the child's `max_memory_bytes`.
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

Limits stated in every report: 200,000 files walked (`-max-files` raises it), 2 MiB per file and 4,096 entries per
directory (the Go reader's fixed bounds: no flag raises them, and a file or directory over one is U7 with
`max_file_bytes` or `max_directory_entries` in `limits.reached`), the deadline and the child's memory ceiling
(`limits.max_memory_bytes`). None was reached. The view's cause values are a new closed set, listed in the schema:
`U1-unparsable-followed-file`, `U2-unresolved-provider-import`, `U3-nested-module-in-provider`, `U4-embed-unknown`,
`U5-native-reach-outside-directory`, `U6-unread-file`, `U7-walk-limit`, `no-module-file`, `widen-incomplete` (a
widened unit that could not be listed whole, naming the unit and the reason). The reasons are another: `import`,
`unit member`, `embed`, `compiled companion`, `tool line`, `linkname`, `default.pgo`.

`passed_through_directories` lists the in-module directories outside the consumer and the provider whose admitted
non-test Go files were followed to reach the provider; they are not kept. Only fathom has any: 23, all under
`third_party/app-kit` and `third_party/scip`, and following them adds no needed directory (30 before and after).

## 4. B1 and B2: directories

Truth is `go list -e -deps -test` of the consumer packages over the five platforms, test variants folded, restricted
to provider directories, plus in-module tool packages (none on any subject). Missing is 0 on every complete subject,
measured against the toolchain. The 25 tailscale extras are the count's 25 (24 start at
`cmd/tailscaled/with_cli.go:12`, custom tag `ts_include_cli`; `net/wsconn` starts at
`control/controlhttp/client_js.go:16`, js outside the five, and `derp/derphttp/websocket.go:14`, custom tag
`ts_debug_websockets`); the full list with every reach is the grade's `b2_extra_explained`. As the brief's correction
(a) says, the unexplained count is zero by construction for import edges; only a linkname edge can make it nonzero,
and `TestNeedsRuleFixtures` shows a linkname edge reaching a provider package from a root and from a provider file.
`TestNeedsHarnessLinknameExtraIsUnexplained` runs the B2 harness on the fixture's linkname reach (`lib/a/a.go`, which
every platform builds, to `lib/e`) with a truth that lacks `lib/e`, and the harness counts one unexplained extra.

## 5. B3 and B5: files and embeds

B3 compares, per needed directory, the kept Go files labelled `selected` with `GoFiles`, `CgoFiles` and the
`IgnoredGoFiles` whose header does not name `ignore`, over the five platforms, and the kept compiled companions with
the compiled lists. The label check: a file labelled `no build selects` is in no platform's `GoFiles` or `CgoFiles`.
Whether a header names `ignore` comes from `go list` alone, not from the product: a second listing with
`-find -tags ignore` (against a scratch copy of the module files, since files the tag admits may import modules
`go.mod` does not name), and a file names `ignore` when the tag moves it between the built and the ignored lists on
some platform. A file that names `ignore` only where that changes nothing on the five platforms would read as not
naming it and show as a difference; none did.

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

Round 2 added a fixture test per defect the review found (`pkg/lang/deps/needs_round2_test.go`): a directory
outside the consumer and the provider passed through with its chain; `widen-incomplete` on a deadline, on
`max_files`, on a symlinked unit, and dot directories walked inside a unit; a tool line and a linkname path behind a
local `replace` as U2; a symlink along an include path or a `-I`/`-L` directory as U5; a 3 MiB Go file as U7
`max_file_bytes`; `.cc`, `.cpp`, `.m`, `.hpp` companions and a consumer `.c` file scanned for U5; a file with no
package clause that is not followed raising no U1. Of these the subjects exercise only the pass-through: fathom
passes through 23 directories (section 9); none of the others occurs in them.

Round 3 added a fixture test per defect the third review found (`pkg/lang/deps/needs_round3_test.go`) and the
closed list of outcomes (`pkg/lang/deps/needs_outcomes_test.go`): a tool line and a nested module import behind a
local `replace` under the module path as U2; a `testdata` or underscore directory reached from a consumer test file
passed through, with and without `-consumer`; a module file over 2 MiB as U7 `max_file_bytes` and one that does not
parse as U6; a quoted `#import` as U5 in a native file and a preamble; an unread file outside the provider widened
to the provider; and eleven native forms that stop the reading (`-isystem`, `-iquote`, `-include`, `-F`, a linker
argument with a path, a bare archive operand, a computed include, an unkept file of the directory, SWIG, Fortran and
assembler includes) beside the inert forms that do not. The subjects exercise none of these: section 11.

## 9. B9 on fathom

The scratch tree holds only the consumer directories the view reports (212), the directories it passed through
(23), each with its subdirectories that hold no package of their own (testdata, embed targets), the module files
and the 152 kept files. A package subdirectory is copied only when the view lists it, so a directory the view failed
to follow cannot be hidden by the copy. Round 1 copied every file outside the provider instead; that hid the
pass-through defect the review found, and round 2 reverted it.

`go build`, `go vet` and `go test -run '^$' -exec true` of the 212 consumer packages pass on darwin/arm64,
darwin/amd64, linux/amd64 (cgo on) and linux/arm64. The three consumer directories that hold test files only
(`rules`, `schema/dependency-boundaries`, `schema/dependency-edges`) are left out of the `go build` arguments, which
refuse such a package, and stay in vet and test. On windows/amd64 every step fails in the consumer's own Unix-only
files (`syscall.Flock`, `syscall.O_NOFOLLOW`, `syscall.Stat_t`); a manual `go build` of those packages on the
unmodified pinned tree fails the same way, so fathom does not compile for Windows and that platform reads not
measured. No failing step names a provider package or a missing file.

Cgo: on every subject four of the five platforms (darwin/arm64, darwin/amd64, linux/arm64, windows/amd64) built with
cgo off, because no C cross-compiler is installed here; the cgo files of each provider are built on linux/amd64 only.
The tailscale windows/amd64 `go vet` failure was compared with unmodified upstream by a manual run, not by the
harness: the same nine `composites` findings at the same nine positions.

Round 2 refetched every pin, toolchain and module cache into a scratch directory outside the repository. `go mod
download all` there added lines to the scratch trees' `go.sum` files (never to `go.mod`); the trees are otherwise at
their pins.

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
- Round 2 (the maintainer's review of pull request 431), one row per item, is in the pull request body; every item
  is applied and none changes a bar's verdict.
- Follow-up at the time of the development read: `vendor/` and workspace providers (R1, LX-67b), references that are not Go imports
  (LX-69), the check (LX-68), and narrowing B5's exclusion from any `go list` error to an embed error.

## 11. B10: generated trees (round 3; round 4 in section 0)

`TestNeedsB10GeneratedDifferential` (`pkg/lang/deps/needs_b10_test.go`) builds 300 module trees by seed (PCG, seeds
1 to 300) inside the test: `cmd/app` and optional `cmd/two`, `tools/x`, `mid`, `mid2`, `testdata/fake`,
`_hidden/h`, a nested module `sub`, and in the provider `lib` the packages `a`, `b`, `c`, `d/e`, `_u`,
`testdata/t`, a nested module `lib/nest` and a tool package `lib/gen` (a plain package, a nested module under the
module path replaced to `./lib/gen`, or one outside it). Each nested module is not required, required and replaced
locally, or required and replaced to a remote module; some module files carry an unrelated remote `replace` or are
padded past 2 MiB, and some Go files are. Imports run from earlier to later packages of a seeded order, each in a
plain file, a test file, a `linux`, `customtag`, `ignore` or `!linux && !windows` file, a `+build` file or a
`_windows.go` file; a fifth of the packages carry an embed line, one in ten of them without its file. The consumer
is the whole module outside `lib`, `cmd/app` or `cmd/...`, a fifth with `-no-tests`. The truth is
`go list -e -deps -test` of the consumer's packages, plus `go list -e -deps tool`, offline (`GOPROXY=off`,
`GOWORK=off`), on linux/amd64, windows/arm64 with `-tags customtag` and darwin/amd64, restricted to provider
directories. It runs in about 20 seconds on four cores, so it is in the ordinary test run (skipped under `-short`
or without `go` on the path).

| | Before round 3 | After round 3 |
|---|---|---|
| read complete | 156 | 135 |
| complete without a toolchain directory | 17 (seeds 6, 14, 52, 66, 91, 92, 118, 162, 179, 181, 200, 239, 243, 264, 271, 279, 289) | 0 |
| not complete, seeds by cause (a seed may count under several) | U2 100, U3 32, U4 24, U7 18 | U2 117, U3 30, U4 25, U7 23 |
| widen keeps every toolchain directory without proof, or says the listing is partial (reported, not gated) | 103 of 144 | 157 of 165 |

Seeds each item fixed: item 1 (the local `replace` check first) 52, 264 and 271, and with item 7 also 6, 66, 91,
162, 200 and 243; item 2 (pass-through of skipped directories) 92 and 179, which now read complete with the missing
directory needed; item 3 (an unreadable module file) 181, 279 and 289; item 7 (an in-module package the reader
refuses is a stopper, not listed) 14, 118 and 239. Six seeds that were not false completes now read not complete for
the same reasons (19, 95, 169, 204, 248, 288). Items 4 and 5 fix no B10 seed: the bar grades directories and the
trees hold no native file, and widen is reported, not gated; their fixture tests carry them.

The reader refuses every import under the module path when the module file holds a `replace` of a path under it
(`goModBlockedModules`), so each such seed reads not complete with U2: that is the largest share of the 165. It is
the public reader's rule and bar B7 keeps it unchanged.

The four complete subjects read byte-identical JSON before and after round 3 (`fathom-lang needs` built from each,
same options), so no bar B1 to B9 moves and none was rerun; the negative control stays not complete, its U2
stoppers 45 to 89 (an external import with a workspace file present is now a stopper, not proven outside).
