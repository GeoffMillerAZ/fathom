LX-67 count: GO
fathom truth 30, needed 30, missing 0, extra unexplained 0 (by construction for import edges), complete; tailscale truth 292, needed 317, missing 0, extra unexplained 0 (by construction for import edges), complete; rclone truth 289, needed 289, missing 0, extra unexplained 0 (by construction for import edges), complete; cli truth 318, needed 318, missing 0, extra unexplained 0 (by construction for import edges), complete; prometheus (negative control) truth 98, needed 0, missing 98, extra unexplained 0 (by construction for import edges), not complete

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
- Round 2 (after an independent review): imports come from an import-only header parse, as the toolchain
  reads them, and directives from a lexical scan of the comments, so a body syntax error no longer hides a
  header import; U1 is recorded where a file is followed, whichever call parsed it first
  (`TestLX67U1HeaderOnly`, three cases written at test time because the repository's gofmt hooks refuse
  committed files with syntax errors). Extras are listed with the reaches that start them
  (`TestLX67ExplainExtras`, fixture `testdata/lx67-extra`), and C3 is the note's comparison with a label check
  (`TestLX67CompareFiles`, synthetic input). The count was re-run from freshly fetched pins and toolchains; the
  stoppers, directories and gate are unchanged from round 1.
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
package error on any package of the subject's own module; packages of other modules were not counted.

| Subject | Truth | Needed | Missing | Extra | Extra explained | Extra unexplained (by construction for import edges) | Complete |
|---|---:|---:|---:|---:|---:|---:|---|
| fathom | 30 | 30 | 0 | 0 | 0 | 0 | yes |
| tailscale | 292 | 317 | 0 | 25 | 25 | 0 | yes |
| rclone | 289 | 289 | 0 | 0 | 0 | 0 | yes |
| cli | 318 | 318 | 0 | 0 | 0 | 0 | yes |
| prometheus | 98 | 0 | 98 | 0 | 0 | 0 | no |

**Extra unexplained 0 holds by construction for import edges.** An extra counts as unexplained only when an
edge into it starts at a file some platform builds; any import in such a file puts its target in that
platform's `go list -deps` output, so the target is in the truth. Only a `//go:linkname` edge could make the count
nonzero, and these subjects have no linkname line naming a provider package (section 6). It is reported, not
evidence. Missing 0 is measured against `go list`, independently of the prototype, and could have been anything.

Every extra, with the reaches that start every chain into it (origins: reaches not through another extra), and
why no five-platform build with default tags selects that file, by `go/build` `MatchFile` on each of the five
platforms with and without the named tag. Tailscale's 25 (the other subjects have none):

| Extra | Origin file and line, and why no default build selects it | Reached through listed extras |
|---|---|---|
| `client/freedesktop` | `cmd/tailscaled/with_cli.go:12` custom tag ts_include_cli | `client/systray` |
| `client/systray` | `cmd/tailscaled/with_cli.go:12` custom tag ts_include_cli | `cmd/tailscale/cli` |
| `client/tailscale` | `cmd/tailscaled/with_cli.go:12` custom tag ts_include_cli | `internal/client/tailscale`, `util/authretry` |
| `cmd/tailscale/cli` | `cmd/tailscaled/with_cli.go:12` custom tag ts_include_cli | direct |
| `cmd/tailscale/cli/ffcomplete` | `cmd/tailscaled/with_cli.go:12` custom tag ts_include_cli | `cmd/tailscale/cli` |
| `cmd/tailscale/cli/ffcomplete/internal` | `cmd/tailscaled/with_cli.go:12` custom tag ts_include_cli | `cmd/tailscale/cli/ffcomplete` |
| `cmd/tailscale/tsdnsjsonv0` | `cmd/tailscaled/with_cli.go:12` custom tag ts_include_cli | `cmd/tailscale/cli` |
| `cmd/tailscale/tsroutecheckjsonv0` | `cmd/tailscaled/with_cli.go:12` custom tag ts_include_cli | `cmd/tailscale/cli` |
| `feature/awsparamstore` | `cmd/tailscaled/with_cli.go:12` custom tag ts_include_cli | `feature/condregister/awsparamstore` |
| `feature/capture/dissector` | `cmd/tailscaled/with_cli.go:12` custom tag ts_include_cli | `cmd/tailscale/cli` |
| `feature/condregister/awsparamstore` | `cmd/tailscaled/with_cli.go:12` custom tag ts_include_cli | `cmd/tailscale/cli` |
| `feature/condregister/identityfederation` | `cmd/tailscaled/with_cli.go:12` custom tag ts_include_cli | `cmd/tailscale/cli` |
| `feature/condregister/oauthkey` | `cmd/tailscaled/with_cli.go:12` custom tag ts_include_cli | `cmd/tailscale/cli` |
| `feature/identityfederation` | `cmd/tailscaled/with_cli.go:12` custom tag ts_include_cli | `feature/condregister/identityfederation` |
| `feature/oauthkey` | `cmd/tailscaled/with_cli.go:12` custom tag ts_include_cli | `feature/condregister/oauthkey` |
| `gokrazy/mkfs` | `cmd/tailscaled/with_cli.go:12` custom tag ts_include_cli | `cmd/tailscale/cli` |
| `internal/client/tailscale` | `cmd/tailscaled/with_cli.go:12` custom tag ts_include_cli | `cmd/tailscale/cli`, `feature/awsparamstore`, `feature/identityfederation`, `feature/oauthkey` |
| `net/wsconn` | `control/controlhttp/client_js.go:16` platform outside the five (file name suffix js); `derp/derphttp/websocket.go:14` custom tag ts_debug_websockets | direct |
| `tempfork/spf13/cobra` | `cmd/tailscaled/with_cli.go:12` custom tag ts_include_cli | `cmd/tailscale/cli/ffcomplete`, `cmd/tailscale/cli/ffcomplete/internal` |
| `util/authretry` | `cmd/tailscaled/with_cli.go:12` custom tag ts_include_cli | `feature/identityfederation`, `feature/oauthkey` |
| `util/prompt` | `cmd/tailscaled/with_cli.go:12` custom tag ts_include_cli | `cmd/tailscale/cli` |
| `util/qrcodes` | `cmd/tailscaled/with_cli.go:12` custom tag ts_include_cli | `cmd/tailscale/cli` |
| `util/quarantine` | `cmd/tailscaled/with_cli.go:12` custom tag ts_include_cli | `cmd/tailscale/cli` |
| `util/stringsx` | `cmd/tailscaled/with_cli.go:12` custom tag ts_include_cli | `client/systray` |
| `wif` | `cmd/tailscaled/with_cli.go:12` custom tag ts_include_cli | `feature/identityfederation` |

24 of the 25 have one origin, `cmd/tailscaled/with_cli.go:12` (`//go:build ts_include_cli`, a custom tag).
`net/wsconn` has two, so no single file starts every reach into it: `control/controlhttp/client_js.go:16`
(`js`, outside the five) and `derp/derphttp/websocket.go:14` (`js || ((linux || darwin) && ts_debug_websockets)`).
The union reading keeps what a non-default tag selects (R2). The per-reach list is in the grade output
(`extra_explained[].reaches`).

## 5. Files (C3)

**The listing comparison holds by construction.** Round 1 compared the kept Go files with the union over the five
platforms of `GoFiles`, `CgoFiles` and `IgnoredGoFiles`, test files dropped. That union is every non-test Go file
of the directory, and E3 keeps every such file, so its zero (954 directories, no difference) compares two
directory listings. It is still reported (`listing_files_only_*_by_construction`, 0 on every subject) and is not
evidence.

C3 as the note defines it compares the kept files labelled `selected` with `GoFiles`, `CgoFiles` and the
`IgnoredGoFiles` whose header does not name `ignore`, over the five platforms. The label check is separate: a
kept file labelled `no build selects` must be in no platform's `GoFiles` or `CgoFiles`. The last Go column counts
the files labelled `selected` that none of the five platforms builds, which is what the union rule added.

| Subject | Directories | With a C3 difference | Kept `selected` | Kept `no build selects` | C3 differences | Label violations | `selected`, no platform builds | Companions kept / in `go list` | Embed files kept / in `go list` |
|---|---:|---:|---:|---:|---:|---:|---:|---|---|
| fathom | 30 | 0 | 152 | 0 | 0 | 0 | 0 | 0 / 0 | 0 / 0 |
| tailscale | 317 | 0 | 1318 | 3 | 0 | 0 | 191 | 0 / 0 | 23 / 23 |
| rclone | 289 | 0 | 734 | 6 | 0 | 0 | 47 | 0 / 0 | 145 / 145 |
| cli | 318 | 0 | 583 | 0 | 0 | 0 | 7 | 0 / 0 | 17 / 13 |

The C3 zero is measured, but narrowly: with every non-test file kept, it can be nonzero only where the union rule
and "the header names `ignore`" disagree, that is a header mixing `ignore` with other tags or a constraint that
does not parse. The label check zero is measured against the toolchain's own selection on five platforms and
could have been nonzero on any subject with `no build selects` files (tailscale 3, rclone 6; on fathom and cli,
with none, it holds by construction). The union rule did work on three subjects: tailscale 191, rclone 47 and cli
7 files are kept `selected` that none of the five builds (custom feature tags, `*_unsupported.go`, other
platforms); on fathom it added none.

The companion zeros are agreement on directories that hold no companion file: the subjects do not exercise E3's
companion rule. The 4 cli embed files kept and absent from `go list` are
`internal/licenses/embed/{linux-386,linux-arm,windows-386,windows-arm64}/PLACEHOLDER`, targets of
`embed_linux_386.go` and its siblings, which are among cli's 7 `selected` files no one of the five builds. The
union keeps them by definition. Embeds are reported here, not gated; see the note on B5 below.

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
complete subjects (minimum 200 and 2; fathom's 30 is at the 30 floor and counts), zero missing, measured. B2 zero
unexplained, by construction for import edges (only a linkname edge could make it nonzero; none occurs), with
every extra listed in section 4. B3 954 directories (minimum 300): the listing comparison is zero by construction;
C3 proper zero differences and zero label violations, measured as section 5 qualifies.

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
